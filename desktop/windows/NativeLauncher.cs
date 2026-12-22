// Native preview uses the shared Go controller, never a shell or Docker.
using System;
using System.Diagnostics;
using System.Drawing;
using System.IO;
using System.Text;
using System.Threading.Tasks;
using System.Windows.Forms;

internal sealed class NativeLauncher : Form
{
    private static readonly string Home = AppDomain.CurrentDomain.BaseDirectory;
    private readonly FlowLayoutPanel panel = new FlowLayoutPanel {
        Dock = DockStyle.Fill, AutoScroll = true, WrapContents = false,
        FlowDirection = FlowDirection.TopDown, Padding = new Padding(18)
    };
    private readonly Label status = new Label {
        Text = "The app and database run on this PC. Keep at least 1 GiB free. Use fictional information only.",
        AutoSize = true, MaximumSize = new Size(450, 0)
    };

    private NativeLauncher()
    {
        Text = "healthctl · Native experimental preview";
        ClientSize = new Size(520, 660);
        StartPosition = FormStartPosition.CenterScreen;
        Controls.Add(panel);
        panel.Controls.Add(new Label { Text = "healthctl", AutoSize = true,
            Font = new Font(SystemFonts.MessageBoxFont.FontFamily, 22) });
        panel.Controls.Add(new Label { Text = File.ReadAllText(Path.Combine(Home,"preview.txt")),
            AutoSize = true, MaximumSize = new Size(450, 0) });
        panel.Controls.Add(status);
        Add("Check this PC before setup", "preflight");
        Add("Open journal or try the demo", "start");
        Add("Connect a model", "settings");
        Add("Set or clear a platform API key…", "platform-key");
        Add("Back up workspace…", "backup");
        Add("Check a backup before rollback…", "check-rollback");
        Add("Restore a backup to a new workspace…", "restore");
        Add("Update workspace…", "update");
        Add("Reset owner password…", "reset-password");
        Add("Save diagnostics…", "logs");
        Add("Stop workspace", "stop");
        Add("Delete active native workspace…", "delete");
        Add("Remove all native preview workspaces…", "uninstall");
        FormClosing += delegate(object sender, FormClosingEventArgs e) { if (!panel.Enabled) e.Cancel = true; };
    }

    private void Add(string caption, string action)
    {
        var button = new Button { Text = caption, AutoSize = true, Padding = new Padding(4) };
        panel.Controls.Add(button);
        button.Click += async delegate {
            string file = "", secret = "";
            if (action == "update" && MessageBox.Show(this,
                "Use only a verified replacement. Keep the original closed. Check the backup before any rollback. Close all journal tabs. Choose a new encrypted backup outside the workspace. This stops the old service and restores a separate copy. Review access and deletions, sign in again and reconnect model accounts if needed.",
                caption, MessageBoxButtons.OKCancel, MessageBoxIcon.Warning, MessageBoxDefaultButton.Button2) != DialogResult.OK) return;
            if (action == "backup" || action == "logs" || action == "update") {
                using (var save = new SaveFileDialog { FileName = action == "update" ? "healthctl-before-update.healthctl" :
                    action == "backup" ? "healthctl.healthctl" : "healthctl-operations.json" }) {
                    if (save.ShowDialog(this) != DialogResult.OK) return;
                    file = save.FileName;
                    if (File.Exists(file)) { status.Text = "Choose a new file. Existing files are kept."; return; }
                }
            }
            if (action == "restore" || action == "check-rollback") {
                using (var open = new OpenFileDialog { CheckFileExists = true, Multiselect = false }) {
                    if (open.ShowDialog(this) != DialogResult.OK) return;
                    file = open.FileName;
                }
            }
            if (action == "backup" || action == "restore" || action == "check-rollback" || action == "update" || action == "platform-key" || action == "reset-password") {
                secret = Prompt(caption,action);
                if (secret == null) return;
            }
            if (action == "delete" || action == "uninstall") {
                string scope = action == "delete" ? "the active native workspace" : "all native preview workspaces, including restored copies";
                if (MessageBox.Show(this,"Permanently delete " + scope + " and all its records? Back up first. External copies remain.",
                    caption,MessageBoxButtons.OKCancel,MessageBoxIcon.Warning,MessageBoxDefaultButton.Button2) != DialogResult.OK) return;
            }
            panel.Enabled = false;
            status.Text = "Working locally. Keep this window open until the operation completes.";
            var elapsed = Stopwatch.StartNew();
            var progress = new Timer { Interval = 1000 };
            progress.Tick += delegate { status.Text = "Working locally. Keep this window open. Elapsed " + (int)elapsed.Elapsed.TotalSeconds + " s"; };
            progress.Start();
            try {
                string result = await Task.Run(() => ControlWorkspace(action,file,secret));
                progress.Stop();
                if (action == "preflight" || action == "check-rollback") {
                    MessageBox.Show(this, Environment.OSVersion.VersionString + Environment.NewLine + result, caption, MessageBoxButtons.OK, MessageBoxIcon.Information);
                    status.Text = "Check complete. Active workspace unchanged.";
                    return;
                }
                if (action == "start" || action == "settings" || action == "restore" || action == "update") {
                    Uri link;
                    if (!Uri.TryCreate(result,UriKind.Absolute,out link) || link.Scheme != "http" || link.Host != "127.0.0.1" ||
                        link.UserInfo != "" || link.PathAndQuery != "/" || link.Fragment != "") throw new IOException();
                    Process.Start(new ProcessStartInfo(link.AbsoluteUri + (action == "settings" ? "?desktop=settings" : "")) { UseShellExecute=true });
                }
                status.Text = action == "update" ? "Updated a separate copy. Review access and deletions. Check the backup before any rollback." :
                    action == "restore" ? "Backup opened. Review deletions and access before finishing recovery." :
                    action == "uninstall" ? "Native data removed. Close the launcher before removing the app folder." : "Operation complete.";
            } catch (Exception ex) {
                status.Text = ex is ApplicationException ? ex.Message : "Check the bundled files, free space and workspace permissions.";
            } finally { progress.Dispose(); panel.Enabled = true; secret = ""; }
        };
    }

    private string Prompt(string title,string action)
    {
        bool confirm = action == "backup" || action == "update" || action == "reset-password";
        using (var dialog = new Form { Text = title, AutoSize=true, AutoSizeMode=AutoSizeMode.GrowAndShrink,
            StartPosition=FormStartPosition.CenterParent, FormBorderStyle=FormBorderStyle.FixedDialog }) {
            var fields = new FlowLayoutPanel { FlowDirection=FlowDirection.TopDown,AutoSize=true,Padding=new Padding(14) };
            string hint = action == "platform-key" ? "Platform API key. Leave empty to remove it. Platform billing is separate." :
                action == "reset-password" ? "Choose 12 to 72 bytes. Signs out all devices and disconnects plan accounts." :
                action == "restore" || action == "check-rollback" ? "Backup passphrase" : "Choose at least 12 characters and keep the passphrase separately.";
            var first = new TextBox { UseSystemPasswordChar=true, Width=360 };
            var second = new TextBox { UseSystemPasswordChar=true, Width=360 };
            fields.Controls.Add(new Label { Text=hint,AutoSize=true,MaximumSize=new Size(360,0) });
            fields.Controls.Add(first);
            if (confirm) {
                fields.Controls.Add(new Label { Text="Repeat to confirm",AutoSize=true });
                fields.Controls.Add(second);
            }
            var ok = new Button { Text="Continue",DialogResult=DialogResult.OK,AutoSize=true };
            var cancel = new Button { Text="Cancel",DialogResult=DialogResult.Cancel,AutoSize=true };
            fields.Controls.Add(ok); fields.Controls.Add(cancel); dialog.Controls.Add(fields);
            dialog.AcceptButton=ok; dialog.CancelButton=cancel;
            if (dialog.ShowDialog(this)!=DialogResult.OK) return null;
            if (confirm && first.Text!=second.Text) { status.Text="The entries did not match."; return null; }
            return first.Text;
        }
    }

    private static string ControlWorkspace(string action,string file,string secret)
    {
        if (file.Contains("\"") || file.EndsWith("\\")) throw new IOException();
        string command = action == "settings" ? "start" : action;
        var start = new ProcessStartInfo(Path.Combine(Home,"healthctl-local.exe"),
            command + (file=="" ? "" : " \"" + file + "\"")) {
            WorkingDirectory=Home, UseShellExecute=false, CreateNoWindow=true,
            RedirectStandardInput=true, RedirectStandardOutput=true, RedirectStandardError=true
        };
        start.EnvironmentVariables.Remove("HEALTHCTL_DESKTOP_STATE");
        using (Process child = Process.Start(start)) {
            byte[] bytes = Encoding.UTF8.GetBytes(secret + "\n");
            child.StandardInput.BaseStream.Write(bytes,0,bytes.Length);
            child.StandardInput.Close();
            Array.Clear(bytes,0,bytes.Length);
            Task<string> output=child.StandardOutput.ReadToEndAsync(), error=child.StandardError.ReadToEndAsync();
            child.WaitForExit();
            if (child.ExitCode!=0) throw new ApplicationException(error.Result.Trim());
            return output.Result.Trim();
        }
    }

    [STAThread]
    public static void Main()
    {
        Application.EnableVisualStyles();
        Application.SetCompatibleTextRenderingDefault(false);
        Application.Run(new NativeLauncher());
    }
}
