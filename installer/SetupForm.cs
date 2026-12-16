using System;
using System.Diagnostics;
using System.Drawing;
using System.IO;
using System.Threading.Tasks;
using System.Windows.Forms;

namespace Wassim.Setup
{
    internal sealed class SetupForm : Form
    {
        static readonly Color Ink = Color.FromArgb(22, 47, 65);
        static readonly Color Muted = Color.FromArgb(74, 96, 109);
        static readonly Color Teal = Color.FromArgb(0, 106, 94);
        static readonly Color Warning = Color.FromArgb(152, 72, 6);
        static readonly Color Surface = Color.FromArgb(241, 246, 248);

        readonly Installer installer;
        readonly Label[] states = new Label[4];
        readonly LinkLabel[] links = new LinkLabel[4];
        readonly Label status;
        readonly ProgressBar progress;
        readonly TextBox details;
        readonly Button close, action;
        bool running;

        public int ExitCode { get; private set; }

        public SetupForm(Installer installer)
        {
            this.installer = installer;
            ExitCode = 1;
            SuspendLayout();
            AutoScaleDimensions = new SizeF(96, 96);
            AutoScaleMode = AutoScaleMode.Dpi;
            StartPosition = FormStartPosition.CenterScreen;
            Text = installer.Remove ? "Remove DIALux MCP" : "DIALux MCP Setup";
            Icon = Icon.ExtractAssociatedIcon(Application.ExecutablePath);
            Font = new Font("Segoe UI", 10);
            BackColor = Color.White;
            ForeColor = Ink;
            ClientSize = new Size(580, 492);
            MinimumSize = new Size(540, 480);

            var page = new TableLayoutPanel { Dock = DockStyle.Fill, ColumnCount = 1, RowCount = 4 };
            page.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100));
            page.RowStyles.Add(new RowStyle(SizeType.AutoSize));
            page.RowStyles.Add(new RowStyle(SizeType.AutoSize));
            page.RowStyles.Add(new RowStyle(SizeType.Percent, 100));
            page.RowStyles.Add(new RowStyle(SizeType.AutoSize));
            Controls.Add(page);

            var header = new TableLayoutPanel {
                Dock = DockStyle.Fill, AutoSize = true, Margin = Padding.Empty, ColumnCount = 1,
                BackColor = Ink, Padding = new Padding(23, 15, 23, 17)
            };
            header.Controls.Add(Caption("WINDOWS  x64     /     v0.1.0-preview.4", 9, Color.FromArgb(143, 227, 211), true));
            header.Controls.Add(Caption("Wassim DIALux MCP", 19, Color.White, true));
            page.Controls.Add(header, 0, 0);

            var checks = new TableLayoutPanel {
                Dock = DockStyle.Fill, AutoSize = true, ColumnCount = 3, RowCount = 6,
                Margin = new Padding(23, 16, 23, 8)
            };
            checks.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 56));
            checks.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 44));
            checks.ColumnStyles.Add(new ColumnStyle(SizeType.AutoSize));
            status = Caption("Checking requirements", 13, Ink, true);
            status.AutoEllipsis = true;
            checks.Controls.Add(status, 0, 0);
            checks.SetColumnSpan(status, 3);
            progress = new ProgressBar { Dock = DockStyle.Fill, Height = 7, Margin = new Padding(3, 10, 3, 13) };
            checks.Controls.Add(progress, 0, 1);
            checks.SetColumnSpan(progress, 3);
            AddCheck(checks, 0, "DIALux evo 14.1", "https://www.dialux.com/en-GB/download");
            AddCheck(checks, 1, ".NET 8 Desktop Runtime x64", "https://dotnet.microsoft.com/en-us/download/dotnet/8.0");
            AddCheck(checks, 2, "Codex CLI", "https://developers.openai.com/codex/cli/");
            AddCheck(checks, 3, "ODA File Converter (DWG)", "https://www.opendesign.com/guestfiles/oda_file_converter");
            page.Controls.Add(checks, 0, 1);

            var note = new Panel {
                BackColor = Surface, Dock = DockStyle.Fill, Padding = new Padding(12),
                Margin = new Padding(26, 3, 26, 5)
            };
            details = new TextBox {
                Dock = DockStyle.Fill, BorderStyle = BorderStyle.None, BackColor = Surface,
                ForeColor = Ink, Multiline = true, ReadOnly = true, ScrollBars = ScrollBars.Vertical,
                AccessibleName = "Setup details"
            };
            note.Controls.Add(details);
            page.Controls.Add(note, 0, 2);

            var buttons = new FlowLayoutPanel {
                Dock = DockStyle.Fill, FlowDirection = FlowDirection.RightToLeft,
                AutoSize = true, Margin = new Padding(20, 10, 23, 16)
            };
            close = MakeButton("Close", Ink, Color.White);
            close.Click += delegate { Close(); };
            action = MakeButton("Check again", Teal, Color.White);
            action.Click += delegate {
                if (ExitCode == 0) Open(installer.Folder);
                else StartSetup();
            };
            buttons.Controls.Add(close);
            buttons.Controls.Add(action);
            page.Controls.Add(buttons, 0, 3);
            CancelButton = close;
            ResumeLayout(true);
        }

        static Label Caption(string text, float size, Color color, bool bold)
        {
            return new Label {
                Text = text, AutoSize = true, UseMnemonic = false, ForeColor = color,
                Anchor = AnchorStyles.Left, Font = new Font("Segoe UI", size, bold ? FontStyle.Bold : FontStyle.Regular),
                Margin = new Padding(3, 4, 3, 4)
            };
        }

        static Button MakeButton(string text, Color background, Color foreground)
        {
            var button = new Button {
                Text = text, AutoSize = true, BackColor = background, ForeColor = foreground,
                FlatStyle = FlatStyle.Flat, Padding = new Padding(17, 4, 17, 4)
            };
            button.FlatAppearance.BorderSize = 0;
            return button;
        }

        void AddCheck(TableLayoutPanel grid, int row, string title, string url)
        {
            grid.Controls.Add(Caption(title, 10, Ink, false), 0, row + 2);
            states[row] = Caption("Checking", 9.5f, Muted, true);
            grid.Controls.Add(states[row], 1, row + 2);
            var link = new LinkLabel {
                Text = "Download", AutoSize = true, Anchor = AnchorStyles.Right,
                AccessibleName = "Get " + title, LinkColor = Teal, Visible = false
            };
            link.LinkClicked += delegate { Open(url); };
            links[row] = link;
            grid.Controls.Add(link, 2, row + 2);
        }

        void Open(string path)
        {
            try { Process.Start(new ProcessStartInfo(path) { UseShellExecute = true }); }
            catch (Exception) { details.Text = "Windows could not open this location.\r\n" + path; }
        }

        void UpdateChecks()
        {
            Dependencies d = installer.Deps;
            if (d == null) return;
            bool versionOk = d.DialuxExe != null && d.DialuxVersion == "5.14.1.2";
            SetCheck(0, versionOk, d.DialuxExe == null ? "Missing" :
                versionOk ? "Ready   5.14.1.2" : "Need 5.14.1.2");
            SetCheck(1, d.DotnetVersion != null, d.DotnetVersion == null ? "Missing" : "Ready   " + d.DotnetVersion);
            SetCheck(2, d.CodexExe != null, d.CodexExe == null ? "Missing" : "Ready");
            SetCheck(3, d.OdaExe != null, d.OdaExe == null ? "Optional" : "Ready");
        }

        void SetCheck(int row, bool ready, string label)
        {
            states[row].ForeColor = ready ? Teal : row == 3 ? Muted : Warning;
            states[row].Text = label;
            links[row].Visible = !ready;
        }

        protected override void OnFormClosing(FormClosingEventArgs e)
        {
            base.OnFormClosing(e);
            if (running && e.CloseReason == CloseReason.UserClosing) e.Cancel = true;
        }

        protected override void OnShown(EventArgs e)
        {
            base.OnShown(e);
            StartSetup();
        }

        void Report(int percent, string message)
        {
            if (InvokeRequired) {
                Invoke(new Action<int, string>(Report), percent, message);
                return;
            }
            progress.Value = Math.Max(0, Math.Min(100, percent));
            status.Text = message;
            UpdateChecks();
        }

        async void StartSetup()
        {
            if (running) return;
            running = true;
            close.Enabled = action.Visible = false;
            status.ForeColor = Ink;
            progress.Value = 0;
            details.Text = installer.Remove ? "Checking the current installation." :
                installer.Offline ? "Offline setup will use existing dependencies." :
                "Setup downloads and verifies missing components from their publishers. Windows may ask for administrator approval. Keep setup open until the checks finish.";
            try {
                ExitCode = await Task.Run(() => installer.Run(Report));
                details.Text = installer.Message ?? "";
            }
            catch (Exception) {
                ExitCode = 1;
                details.Text = "An unexpected setup error occurred. Check that the installation folder is writable and try again.";
            }
            running = false;
            UpdateChecks();
            if (installer.Deps == null) {
                foreach (var state in states) state.Text = "Not checked";
            }
            bool success = ExitCode == 0;
            status.ForeColor = success ? Teal : Warning;
            status.Text = success ? (installer.Remove ? "Removal complete" : "Installation complete") :
                ExitCode == 3010 ? "Restart Windows" :
                ExitCode == 2 ? "Check the missing requirements" : "Setup could not finish";
            if (success) progress.Value = 100;
            if (String.IsNullOrWhiteSpace(details.Text))
                details.Text = success ? "Restart Codex to refresh the server list." : "Check the requirements and try again.";
            close.Enabled = true;
            action.Text = success ? "Open folder" : "Check again";
            action.Visible = ExitCode == 2 || ExitCode == 1 || (success && !installer.Remove && Directory.Exists(installer.Folder));
            AcceptButton = ExitCode == 2 ? action : close;
            (ExitCode == 2 ? action : close).Focus();
        }
    }
}
