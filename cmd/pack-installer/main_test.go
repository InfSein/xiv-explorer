package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildNSISScriptLanguagesAndStrings(t *testing.T) {
	script, err := buildNSISScript(scriptParams{
		AppName:        "FFXIV Explorer",
		InstallDirName: "FFXIV Explorer",
		LegacyDirNames: []string{"FFXIVExplorer"},
		Identifier:     "io.github.infsein.xivexplorer",
		Version:        "3.1.0",
		Publisher:      "InfSein",
		Copyright:      "© 2026 InfSein",
		ExeName:        "FFXIV Explorer.exe",
		OutFile:        `C:\out\xiv-explorer-setup-3.1.0-amd64.exe`,
		Files:          []stagedFile{{Path: `C:\stage\FFXIV Explorer.exe`}},
		EstimatedKB:    20480,
	})
	if err != nil {
		t.Fatalf("buildNSISScript failed: %v", err)
	}

	if !strings.HasPrefix(script, "Unicode true\n") {
		t.Fatalf("script must enable Unicode mode")
	}

	// English 必须是第一个 MUI_LANGUAGE，作为未内置系统语言的默认回退。
	firstLangIdx := strings.Index(script, "!insertmacro MUI_LANGUAGE ")
	if firstLangIdx < 0 || !strings.HasPrefix(script[firstLangIdx:], "!insertmacro MUI_LANGUAGE \"English\"\n") {
		t.Fatalf("English must be the first MUI_LANGUAGE fallback")
	}

	for _, lang := range supportedInstallerLangs {
		macro := `!insertmacro MUI_LANGUAGE "` + lang.MUI + `"`
		if strings.Count(script, macro) != 1 {
			t.Errorf("expected exactly 1 %s", macro)
		}
		langConst := "${LANG_" + strings.ToUpper(lang.MUI) + "}"
		for _, key := range []string{"STR_DESKTOP_SHORTCUT", "STR_APP_RUNNING", "STR_APP_STUCK"} {
			prefix := "LangString " + key + " " + langConst + " "
			if strings.Count(script, prefix) != 1 {
				t.Errorf("missing or duplicate LangString %s for %s", key, lang.MUI)
			}
		}
	}

	// 确保没有残留硬编码英文提示。
	if strings.Contains(script, "is running. Close it to continue?") {
		t.Errorf("unexpected hardcoded English running message in script")
	}
	for _, want := range []string{
		`InstallDir "C:\Program Files\FFXIV Explorer"`,
		`${GetOptions} $CMDLINE "/D=" $1`,
		`MessageBox MB_OKCANCEL|MB_ICONEXCLAMATION "$(STR_APP_RUNNING)" IDOK close`,
		`MessageBox MB_OK|MB_ICONSTOP "$(STR_APP_STUCK)" /SD IDOK`,
		`!define MUI_FINISHPAGE_SHOWREADME_TEXT "$(STR_DESKTOP_SHORTCUT)"`,
		`RequestExecutionLevel admin`,
		`System::Call 'kernel32::GetDriveTypeW(w "D:\") i .r1'`,
		`StrCpy $INSTDIR "D:\Program Files\FFXIV Explorer"`,
		`StrCpy $INSTDIR "C:\Program Files\FFXIV Explorer"`,
		`ReadRegStr $0 HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\io.github.infsein.xivexplorer" "InstallLocation"`,
		`ReadRegStr $0 HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\io.github.infsein.xivexplorer" "InstallLocation"`,
		`${If} ${FileExists} "$0\FFXIV Explorer.exe"`,
		`StrCmp $0 "FFXIVExplorer" done`,
		`Exec '"$WINDIR\explorer.exe" "$INSTDIR\FFXIV Explorer.exe"'`,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("script missing expected snippet %q", want)
		}
	}
}

func TestFormatWindowsQuadVersion(t *testing.T) {
	cases := map[string]string{
		"3.1.0":        "3.1.0.0",
		"v3.1.2":       "3.1.2.0",
		"3.1.0-beta.1": "3.1.0.0",
		"1.2.3.4":      "1.2.3.4",
		"2":            "2.0.0.0",
		"":             "0.0.0.0",
	}
	for in, want := range cases {
		if got := formatWindowsQuadVersion(in); got != want {
			t.Errorf("formatWindowsQuadVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestShouldExcludeFromInstaller(t *testing.T) {
	excluded := []string{
		"xiv-explorer-setup-3.1.0-amd64.exe",
		"xiv-explorer-portable-3.1.0-windows-amd64.zip",
		"xiv-explorer-3.1.0-windows-amd64.tar.gz",
		"SHA256SUMS.txt",
	}
	for _, name := range excluded {
		if !shouldExcludeFromInstaller(name) {
			t.Errorf("expected %q to be excluded", name)
		}
	}
	included := []string{
		"FFXIV Explorer.exe",
		"icon.png",
		".mygo-files",
	}
	for _, name := range included {
		if shouldExcludeFromInstaller(name) {
			t.Errorf("expected %q to be included", name)
		}
	}
}

func TestPngToICO(t *testing.T) {
	srcImg := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			srcImg.SetNRGBA(x, y, color.NRGBA{R: 40, G: 120, B: 220, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, srcImg); err != nil {
		t.Fatal(err)
	}
	ico, err := pngToICO(pngBuf.Bytes())
	if err != nil {
		t.Fatalf("pngToICO failed: %v", err)
	}
	if len(ico) < 6+16*len(windowsIconSizes) {
		t.Fatalf("ico too small: %d bytes", len(ico))
	}
	var header [3]uint16
	if err := binary.Read(bytes.NewReader(ico[:6]), binary.LittleEndian, &header); err != nil {
		t.Fatal(err)
	}
	if header[0] != 0 || header[1] != 1 || int(header[2]) != len(windowsIconSizes) {
		t.Fatalf("unexpected ICO header: %+v", header)
	}
}

// TestCompileNSISScriptZeroWarnings 在本机具备 makensis 时真实编译脚本，
// 验证全部 11 种语言包、注册表视图与驱动器检测逻辑能够零警告编译通过。
func TestCompileNSISScriptZeroWarnings(t *testing.T) {
	tool := findMakensis()
	if tool == "" {
		t.Skip("makensis not installed in test environment")
	}

	dir := t.TempDir()
	stage := filepath.Join(dir, "stage")
	if err := os.MkdirAll(stage, 0o755); err != nil {
		t.Fatal(err)
	}
	exePath := filepath.Join(stage, "FFXIV Explorer.exe")
	if err := os.WriteFile(exePath, []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 使用简单测试图标验证 MUI_ICON / MUI_UNICON 嵌入。
	srcImg := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	srcImg.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, srcImg); err != nil {
		t.Fatal(err)
	}
	icoBytes, err := pngToICO(pngBuf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	icoPath := filepath.Join(dir, "installer.ico")
	if err := os.WriteFile(icoPath, icoBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	outExe := filepath.Join(dir, "xiv-explorer-setup-3.1.0-amd64.exe")
	script, err := buildNSISScript(scriptParams{
		AppName:        "FFXIV Explorer",
		InstallDirName: "FFXIV Explorer",
		LegacyDirNames: []string{"FFXIVExplorer"},
		Identifier:     "io.github.infsein.xivexplorer",
		Version:        "3.1.0",
		Publisher:      "InfSein",
		Copyright:      "© 2026 InfSein",
		ExeName:        "FFXIV Explorer.exe",
		OutFile:        outExe,
		IconPath:       icoPath,
		Files:          []stagedFile{{Path: exePath}},
		EstimatedKB:    1024,
	})
	if err != nil {
		t.Fatalf("buildNSISScript: %v", err)
	}

	nsiPath := filepath.Join(dir, "installer.nsi")
	if err := writeUTF8BOM(nsiPath, script); err != nil {
		t.Fatal(err)
	}

	out, err := exec.Command(tool, "-V2", nsiPath).CombinedOutput()
	if err != nil {
		t.Fatalf("makensis failed: %v\n%s", err, out)
	}
	if strings.Contains(strings.ToLower(string(out)), "warning") {
		t.Fatalf("makensis emitted warnings:\n%s", out)
	}
	if info, err := os.Stat(outExe); err != nil || info.Size() == 0 {
		t.Fatalf("expected non-empty installer at %s, err=%v", outExe, err)
	}
}
