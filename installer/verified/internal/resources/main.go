// Generate the Windows icon, version data and asInvoker manifest at build time.
package main

import (
	"log"
	"os"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func main() {
	f, err := os.Open("Setup.ico")
	must(err)
	icon, err := winres.LoadICO(f)
	must(err)
	must(f.Close())
	manifest, err := os.ReadFile("Setup.manifest")
	must(err)
	var rs winres.ResourceSet
	must(rs.SetIcon(winres.ID(1), icon))
	must(rs.Set(winres.RT_MANIFEST, winres.ID(1), winres.LCIDDefault, manifest))
	notices, err := os.ReadFile("notices.txt")
	must(err)
	must(rs.Set(winres.RT_RCDATA, winres.ID(101), winres.LCIDDefault, notices))
	vi := version.Info{FileVersion: [4]uint16{0, 1, 4, 3}, ProductVersion: [4]uint16{0, 1, 0, 4}}
	must(vi.Set(0x0409, "ProductName", "Wassim DIALux MCP"))
	must(vi.Set(0x0409, "FileDescription", "Wassim DIALux MCP Setup with Sigstore verification"))
	must(vi.Set(0x0409, "OriginalFilename", "Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-verified-setup.exe"))
	must(vi.Set(0x0409, "FileVersion", "0.1.4.3"))
	must(vi.Set(0x0409, "ProductVersion", "0.1.0-preview.4+setup.3"))
	rs.SetVersionInfo(vi)
	out, err := os.Create("rsrc_windows_amd64.syso")
	must(err)
	must(rs.WriteObject(out, winres.ArchAMD64))
	must(out.Close())
}
