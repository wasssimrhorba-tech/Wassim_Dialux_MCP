package dxf

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Point struct{ X, Y, Z float64 }
type Pair struct {
	Code  int
	Value string
}
type Vertex struct {
	Point   Point
	Flags   int
	Indices []int
	Bulge   float64
}
type Entity struct {
	Type, Layer string
	Pairs       []Pair
	Vertices    []Vertex
}
type Document struct {
	Header       map[string]string
	Entities     []Entity
	Blocks       map[string][]Entity
	BlockRecords map[string]string
	BlockBases   map[string]Point
}

func (e Entity) Value(code int) string {
	for _, p := range e.Pairs {
		if p.Code == code {
			return p.Value
		}
	}
	return ""
}
func (e Entity) Values(code int) []string {
	var out []string
	for _, p := range e.Pairs {
		if p.Code == code {
			out = append(out, p.Value)
		}
	}
	return out
}
func (e Entity) Float(code int) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(e.Value(code)), 64)
	return f
}
func (e Entity) Point(code int) Point {
	return Point{e.Float(code), e.Float(code + 10), e.Float(code + 20)}
}
func (e Entity) Int(code int) int { v, _ := strconv.Atoi(strings.TrimSpace(e.Value(code))); return v }

func (e Entity) Text() string {
	var b strings.Builder
	if e.Type == "MTEXT" {
		for _, p := range e.Pairs {
			if p.Code == 3 || p.Code == 1 {
				b.WriteString(p.Value)
			}
		}
	} else {
		b.WriteString(e.Value(1))
	}
	s := b.String()
	b.Reset()
	for i := 0; i < len(s); {
		if s[i] == '{' || s[i] == '}' {
			i++
			continue
		}
		if s[i] == '\\' && i+1 < len(s) {
			c := s[i+1]
			i += 2
			switch c {
			case 'P', 'X':
				b.WriteByte('\n')
			case '~':
				b.WriteByte(' ')
			case '\\', '{', '}':
				b.WriteByte(c)
			case 'L', 'l', 'O', 'o', 'K', 'k':
			case 'U':
				if i+5 <= len(s) && s[i] == '+' {
					n, err := strconv.ParseUint(s[i+1:i+5], 16, 32)
					if err == nil {
						b.WriteRune(rune(n))
						i += 5
					}
				}
			case 'S':
				end := strings.IndexByte(s[i:], ';')
				if end < 0 {
					end = len(s) - i
				}
				v := strings.NewReplacer("^", "/", "#", "/").Replace(s[i : i+end])
				b.WriteString(v)
				i += end
				if i < len(s) {
					i++
				}
			default:
				if strings.ContainsRune("ACFHQTWacf hqtw", rune(c)) {
					end := strings.IndexByte(s[i:], ';')
					if end >= 0 {
						i += end + 1
					}
				}
			}
			continue
		}
		if i+3 <= len(s) && s[i:i+2] == "%%" {
			switch s[i+2] {
			case 'd', 'D':
				b.WriteRune('°')
			case 'p', 'P':
				b.WriteRune('±')
			case 'c', 'C':
				b.WriteRune('Ø')
			default:
				b.WriteString(s[i : i+3])
			}
			i += 3
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func Open(ctx context.Context, root, path string) (*Document, error) {
	path, err := Convert(ctx, root, path)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Parse reads both modern binary DXF and the ASCII form written by ODA.
func Parse(data []byte) (*Document, error) {
	var pairs []Pair
	var err error
	if bytes.HasPrefix(data, []byte("AutoCAD Binary DXF\r\n\x1a\x00")) {
		pairs, err = binaryPairs(data[22:])
	} else {
		pairs, err = asciiPairs(data)
	}
	if err != nil {
		return nil, err
	}
	d := &Document{Header: map[string]string{}, Blocks: map[string][]Entity{}, BlockRecords: map[string]string{}, BlockBases: map[string]Point{}}
	section := ""
	block := ""
	for i := 0; i < len(pairs); {
		p := pairs[i]
		if p.Code == 0 && p.Value == "SECTION" {
			if i+1 < len(pairs) {
				section = pairs[i+1].Value
			}
			i += 2
			continue
		}
		if p.Code == 0 && p.Value == "ENDSEC" {
			section = ""
			i++
			continue
		}
		if section == "HEADER" {
			if p.Code == 9 && i+1 < len(pairs) {
				d.Header[p.Value] = pairs[i+1].Value
			}
			i++
			continue
		}
		if p.Code != 0 {
			i++
			continue
		}
		j := i + 1
		for j < len(pairs) && pairs[j].Code != 0 {
			j++
		}
		e := Entity{Type: p.Value, Pairs: append([]Pair(nil), pairs[i+1:j]...)}
		e.Layer = e.Value(8)
		if section == "TABLES" && e.Type == "BLOCK_RECORD" {
			d.BlockRecords[e.Value(5)] = e.Value(2)
		}
		if section == "BLOCKS" && e.Type == "BLOCK" {
			block = e.Value(2)
			d.BlockBases[block] = e.Point(10)
			d.Blocks[block] = nil
			i = j
			continue
		}
		if section == "BLOCKS" && e.Type == "ENDBLK" {
			block = ""
			i = j
			continue
		}
		if section != "ENTITIES" && !(section == "BLOCKS" && block != "") {
			i = j
			continue
		}
		if e.Type == "POLYLINE" {
			for j < len(pairs) && pairs[j].Code == 0 && pairs[j].Value == "VERTEX" {
				k := j + 1
				for k < len(pairs) && pairs[k].Code != 0 {
					k++
				}
				v := Entity{Pairs: pairs[j+1 : k]}
				vertex := Vertex{Point: v.Point(10), Flags: v.Int(70), Bulge: v.Float(42)}
				for code := 71; code <= 74; code++ {
					if n := v.Int(code); n != 0 {
						vertex.Indices = append(vertex.Indices, n)
					}
				}
				e.Vertices = append(e.Vertices, vertex)
				j = k
			}
			if j < len(pairs) && pairs[j].Value == "SEQEND" {
				j++
				for j < len(pairs) && pairs[j].Code != 0 {
					j++
				}
			}
		} else if e.Type == "LWPOLYLINE" {
			for _, v := range e.Pairs {
				if v.Code == 10 {
					f, _ := strconv.ParseFloat(v.Value, 64)
					e.Vertices = append(e.Vertices, Vertex{Point: Point{X: f, Z: e.Float(38)}})
				} else if len(e.Vertices) > 0 {
					last := &e.Vertices[len(e.Vertices)-1]
					f, _ := strconv.ParseFloat(v.Value, 64)
					if v.Code == 20 {
						last.Point.Y = f
					}
					if v.Code == 42 {
						last.Bulge = f
					}
				}
			}
		}
		if section == "ENTITIES" {
			d.Entities = append(d.Entities, e)
		} else {
			d.Blocks[block] = append(d.Blocks[block], e)
		}
		i = j
	}
	if len(d.Header) == 0 && len(d.Entities) == 0 && len(d.Blocks) == 0 {
		return nil, errors.New("DXF has no readable sections")
	}
	return d, nil
}

func asciiPairs(data []byte) ([]Pair, error) {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 4096), 64<<20)
	var out []Pair
	line := 0
	for scanner.Scan() {
		line++
		code, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff")))
		if err != nil {
			return nil, fmt.Errorf("DXF line %d: invalid group code: %w", line, err)
		}
		if !scanner.Scan() {
			return nil, fmt.Errorf("DXF group %d has no value", code)
		}
		line++
		s := strings.TrimSuffix(scanner.Text(), "\r")
		if !utf8.ValidString(s) {
			s = decode1252([]byte(s))
		}
		out = append(out, Pair{code, s})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
func decode1252(b []byte) string {
	const extra = "€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008dŽ\u008f\u0090‘’“”•–—˜™š›œ\u009džŸ"
	r := []rune(extra)
	var s strings.Builder
	for _, c := range b {
		if c >= 128 && c < 160 {
			s.WriteRune(r[c-128])
		} else {
			s.WriteRune(rune(c))
		}
	}
	return s.String()
}
func binaryPairs(data []byte) ([]Pair, error) {
	r := bytes.NewReader(data)
	var out []Pair
	for r.Len() > 0 {
		var code uint16
		if err := binary.Read(r, binary.LittleEndian, &code); err != nil {
			return nil, err
		}
		c := int(code)
		var value string
		switch {
		case (c >= 10 && c <= 59) || (c >= 110 && c <= 149) || (c >= 210 && c <= 239) || (c >= 460 && c <= 469) || (c >= 1010 && c <= 1059):
			var v float64
			if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
				return nil, err
			}
			value = strconv.FormatFloat(v, 'g', -1, 64)
		case (c >= 60 && c <= 79) || (c >= 170 && c <= 179) || (c >= 270 && c <= 289) || (c >= 370 && c <= 389) || (c >= 400 && c <= 409) || (c >= 1060 && c <= 1070):
			var v int16
			if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
				return nil, err
			}
			value = strconv.Itoa(int(v))
		case (c >= 90 && c <= 99) || (c >= 420 && c <= 459) || c == 1071:
			var v int32
			if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
				return nil, err
			}
			value = strconv.FormatInt(int64(v), 10)
		case c >= 160 && c <= 169:
			var v int64
			if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
				return nil, err
			}
			value = strconv.FormatInt(v, 10)
		case c >= 290 && c <= 299:
			v, err := r.ReadByte()
			if err != nil {
				return nil, err
			}
			value = strconv.Itoa(int(v))
		case (c >= 310 && c <= 319) || c == 1004:
			n, err := r.ReadByte()
			if err != nil {
				return nil, err
			}
			v := make([]byte, int(n))
			if _, err := io.ReadFull(r, v); err != nil {
				return nil, err
			}
			value = strings.ToUpper(hex.EncodeToString(v))
		default:
			var b []byte
			for {
				v, err := r.ReadByte()
				if err != nil {
					return nil, err
				}
				if v == 0 {
					break
				}
				b = append(b, v)
			}
			value = string(b)
			if !utf8.Valid(b) {
				value = decode1252(b)
			}
		}
		out = append(out, Pair{c, value})
	}
	return out, nil
}

// Measurement returns the geometric measurement for linear/aligned dimensions.
func (e Entity) Measurement() (float64, bool) {
	kind := e.Int(70) & 7
	a, b := e.Point(13), e.Point(14)
	switch kind {
	case 0:
		angle := e.Float(50) * math.Pi / 180
		return math.Abs((b.X-a.X)*math.Cos(angle) + (b.Y-a.Y)*math.Sin(angle)), true
	case 1:
		return math.Hypot(b.X-a.X, b.Y-a.Y), true
	case 3, 4:
		a, b = e.Point(10), e.Point(15)
		v := math.Hypot(a.X-b.X, a.Y-b.Y)
		if kind == 3 {
			v *= 2
		}
		return v, true
	default:
		if e.Value(42) != "" {
			return e.Float(42), true
		}
		return 0, false
	}
}

func resolvePath(root, path string) string {
	if strings.HasPrefix(path, "~"+string(filepath.Separator)) {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[2:])
		}
	}
	if !filepath.IsAbs(path) {
		return filepath.Join(root, path)
	}
	return path
}
