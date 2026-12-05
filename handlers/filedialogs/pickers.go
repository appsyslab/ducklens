package filedialogs

import (
	"context"
	"fmt"
	"strings"
)

func pickDarwin(ctx context.Context, mode string, runner CommandRunner) (PickerResult, error) {
	script := `POSIX path of (choose file with prompt "Select a local CSV or Parquet file")`
	if mode == ModeFolder {
		script = `POSIX path of (choose folder with prompt "Select a local data folder")`
	}

	res, err := runner.Run(ctx, "osascript", "-e", script)
	if err != nil {
		if strings.Contains(res.Stderr, "User canceled") || strings.Contains(res.Stderr, "-128") {
			return PickerResult{Cancelled: true, Mode: mode}, nil
		}
		detail := strings.TrimSpace(res.Stderr)
		if detail == "" {
			detail = err.Error()
		}
		return PickerResult{}, fmt.Errorf("could not open file dialog: %s", detail)
	}

	selected := strings.TrimSpace(res.Stdout)
	if selected == "" {
		return PickerResult{Cancelled: true, Mode: mode}, nil
	}
	if mode == ModeFolder && selected != "/" {
		selected = strings.TrimRight(selected, "/")
	}
	return PickerResult{Path: selected, Cancelled: false, Mode: mode}, nil
}

func pickLinux(ctx context.Context, mode string, runner CommandRunner, getenv EnvLookup) (PickerResult, error) {
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	if strings.TrimSpace(getenv("DISPLAY")) == "" && strings.TrimSpace(getenv("WAYLAND_DISPLAY")) == "" {
		return PickerResult{}, &UnsupportedError{
			Message: "No graphical desktop session detected (DISPLAY/WAYLAND_DISPLAY not set). Use the built-in directory browser or enter a path directly.",
		}
	}

	type toolSpec struct {
		bin  string
		args func(mode string) []string
	}
	tools := []toolSpec{
		{
			bin: "zenity",
			args: func(m string) []string {
				if m == ModeFolder {
					return []string{"--file-selection", "--directory", "--title=Select a local data folder"}
				}
				return []string{"--file-selection", "--title=Select a local CSV or Parquet file"}
			},
		},
		{
			bin: "kdialog",
			args: func(m string) []string {
				if m == ModeFolder {
					return []string{"--getexistingdirectory", ".", "--title", "Select a local data folder"}
				}
				return []string{"--getopenfilename", ".", "--title", "Select a local CSV or Parquet file"}
			},
		},
		{
			bin: "yad",
			args: func(m string) []string {
				if m == ModeFolder {
					return []string{"--file", "--directory", "--title=Select a local data folder"}
				}
				return []string{"--file", "--title=Select a local CSV or Parquet file"}
			},
		},
	}

	var chosen *toolSpec
	var binPath string
	for i := range tools {
		if p, err := runner.LookPath(tools[i].bin); err == nil && strings.TrimSpace(p) != "" {
			chosen = &tools[i]
			binPath = p
			break
		}
	}

	if chosen == nil {
		return PickerResult{}, &UnsupportedError{
			Message: "No native dialog tool found (install zenity, kdialog, or yad). Use the built-in directory browser or enter a path directly.",
		}
	}

	res, err := runner.Run(ctx, binPath, chosen.args(mode)...)
	if err != nil {
		// zenity, kdialog, and yad return exit code 1 on cancel (yad also uses 252 on window close).
		if res.ExitCode == 1 || (chosen.bin == "yad" && res.ExitCode == 252) {
			return PickerResult{Cancelled: true, Mode: mode}, nil
		}
		detail := strings.TrimSpace(res.Stderr)
		if detail == "" {
			detail = err.Error()
		}
		return PickerResult{}, fmt.Errorf("could not open %s dialog: %s", chosen.bin, detail)
	}

	selected := strings.TrimSpace(res.Stdout)
	if selected == "" {
		return PickerResult{Cancelled: true, Mode: mode}, nil
	}
	if mode == ModeFolder && selected != "/" {
		selected = strings.TrimRight(selected, "/")
	}
	return PickerResult{Path: selected, Cancelled: false, Mode: mode}, nil
}

const windowsCancelExitCode = 10

func pickWindows(ctx context.Context, mode string, runner CommandRunner) (PickerResult, error) {
	var shellBin string
	for _, candidate := range []string{"pwsh", "powershell.exe", "powershell"} {
		if p, err := runner.LookPath(candidate); err == nil && strings.TrimSpace(p) != "" {
			shellBin = p
			break
		}
	}
	if shellBin == "" {
		return PickerResult{}, &UnsupportedError{
			Message: "PowerShell was not found to open a native Windows file dialog. Use the built-in directory browser or enter a path directly.",
		}
	}

	var script string
	if mode == ModeFolder {
		script = `[Console]::OutputEncoding = [System.Text.Encoding]::UTF8; ` +
			`Add-Type -AssemblyName System.Windows.Forms; ` +
			`$d = New-Object System.Windows.Forms.FolderBrowserDialog; ` +
			`$d.Description = 'Select a local data folder'; ` +
			`$d.UseDescriptionForTitle = $true; ` +
			`if ($d.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { [Console]::WriteLine($d.SelectedPath); exit 0 }; ` +
			`exit 10`
	} else {
		script = `[Console]::OutputEncoding = [System.Text.Encoding]::UTF8; ` +
			`Add-Type -AssemblyName System.Windows.Forms; ` +
			`$d = New-Object System.Windows.Forms.OpenFileDialog; ` +
			`$d.Title = 'Select a local CSV or Parquet file'; ` +
			`$d.Filter = 'Data files (*.parquet;*.csv;*.tsv;*.gz)|*.parquet;*.csv;*.tsv;*.gz|All files (*.*)|*.*'; ` +
			`if ($d.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { [Console]::WriteLine($d.FileName); exit 0 }; ` +
			`exit 10`
	}

	res, err := runner.Run(ctx, shellBin, "-NoProfile", "-NonInteractive", "-STA", "-Command", script)
	if err != nil {
		if res.ExitCode == windowsCancelExitCode {
			return PickerResult{Cancelled: true, Mode: mode}, nil
		}
		detail := strings.TrimSpace(res.Stderr)
		if detail == "" {
			detail = err.Error()
		}
		return PickerResult{}, fmt.Errorf("could not open Windows file dialog: %s", detail)
	}

	selected := strings.TrimSpace(res.Stdout)
	if selected == "" {
		return PickerResult{Cancelled: true, Mode: mode}, nil
	}
	return PickerResult{Path: selected, Cancelled: false, Mode: mode}, nil
}

func pickUnsupported() (PickerResult, error) {
	return PickerResult{}, &UnsupportedError{
		Message: "Native file picker is not supported on this operating system. Use the built-in directory browser or enter a path directly.",
	}
}
