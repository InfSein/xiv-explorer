package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type mygoConfig struct {
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	Identifier string `json:"identifier"`
	Version    string `json:"version"`
	Copyright  string `json:"copyright"`
	Publisher  string `json:"publisher"`
	Icon       string `json:"icon"`
	Out        string `json:"out"`
	Windows    struct {
		DisplayName    string `json:"displayName"`
		InstallDirName string `json:"installDirName"`
	} `json:"windows"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "pack-installer: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fsFlags := flag.NewFlagSet("pack-installer", flag.ContinueOnError)
	configPath := fsFlags.String("config", "mygo.json", "path to mygo.json")
	arch := fsFlags.String("arch", "amd64", "target Windows architecture (amd64 or arm64)")
	versionOverride := fsFlags.String("version", "", "override version from mygo.json")
	stageDir := fsFlags.String("stage", "", "staged Windows build directory (default: <out>/windows-<arch>)")
	outFile := fsFlags.String("out", "", "output installer exe path (default: <stage>/<slug>-setup-<version>-<arch>.exe)")
	makensisPath := fsFlags.String("makensis", "", "explicit path to makensis binary")
	if err := fsFlags.Parse(args); err != nil {
		return err
	}

	targetArch := strings.TrimSpace(*arch)
	if targetArch == "" {
		return errors.New("missing -arch")
	}

	absConfig, err := filepath.Abs(*configPath)
	if err != nil {
		return fmt.Errorf("resolve config path: %w", err)
	}
	projectRoot := filepath.Dir(absConfig)

	cfg, err := loadMygoConfig(absConfig)
	if err != nil {
		return err
	}
	if v := strings.TrimSpace(*versionOverride); v != "" {
		cfg.Version = strings.TrimPrefix(v, "v")
	}
	if cfg.Out == "" {
		cfg.Out = "build"
	}

	stage := strings.TrimSpace(*stageDir)
	if stage == "" {
		stage = filepath.Join(projectRoot, cfg.Out, "windows-"+targetArch)
	} else if !filepath.IsAbs(stage) {
		stage = filepath.Join(projectRoot, stage)
	}

	out := strings.TrimSpace(*outFile)
	if out == "" {
		out = filepath.Join(stage, fmt.Sprintf("%s-setup-%s-%s.exe", cfg.Slug, cfg.Version, targetArch))
	} else if !filepath.IsAbs(out) {
		out = filepath.Join(projectRoot, out)
	}

	tool := strings.TrimSpace(*makensisPath)
	if tool == "" {
		tool = findMakensis()
	}
	if tool == "" {
		return errors.New("makensis not found: install NSIS (e.g. apt install nsis or https://nsis.sourceforge.io)")
	}

	exeName := cfg.Name + ".exe"
	files, totalBytes, err := collectStagedFiles(stage, exeName)
	if err != nil {
		return err
	}

	workDir, err := os.MkdirTemp("", "xiv-pack-installer-")
	if err != nil {
		return fmt.Errorf("create temp work dir: %w", err)
	}
	defer os.RemoveAll(workDir)

	var iconPath string
	if strings.TrimSpace(cfg.Icon) != "" {
		srcIcon := cfg.Icon
		if !filepath.IsAbs(srcIcon) {
			srcIcon = filepath.Join(projectRoot, srcIcon)
		}
		pngBytes, err := os.ReadFile(srcIcon)
		if err != nil {
			return fmt.Errorf("read icon %s: %w", srcIcon, err)
		}
		icoBytes, err := pngToICO(pngBytes)
		if err != nil {
			return fmt.Errorf("encode installer icon: %w", err)
		}
		iconPath = filepath.Join(workDir, "installer.ico")
		if err := os.WriteFile(iconPath, icoBytes, 0o644); err != nil {
			return fmt.Errorf("write installer icon: %w", err)
		}
	}

	appName := strings.TrimSpace(cfg.Windows.DisplayName)
	if appName == "" {
		appName = cfg.Name
	}
	installDirName := strings.TrimSpace(cfg.Windows.InstallDirName)
	if installDirName == "" {
		installDirName = appName
	}

	params := scriptParams{
		AppName:        appName,
		InstallDirName: installDirName,
		LegacyDirNames: []string{"FFXIVExplorer"},
		Identifier:     cfg.Identifier,
		Version:        cfg.Version,
		Publisher:      cfg.Publisher,
		Copyright:      cfg.Copyright,
		ExeName:        exeName,
		OutFile:        out,
		IconPath:       iconPath,
		Files:          files,
		EstimatedKB:    max(1, (totalBytes+1023)/1024),
	}

	script, err := buildNSISScript(params)
	if err != nil {
		return fmt.Errorf("generate NSIS script: %w", err)
	}
	nsiPath := filepath.Join(workDir, "installer.nsi")
	if err := writeUTF8BOM(nsiPath, script); err != nil {
		return fmt.Errorf("write NSIS script: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	cmd := exec.Command(tool, "-V2", nsiPath)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("makensis failed: %w\n%s", err, strings.TrimSpace(string(output)))
	}
	if trimmed := strings.TrimSpace(string(output)); trimmed != "" {
		fmt.Println(trimmed)
	}
	fmt.Printf("Created Windows installer: %s\n", out)
	return nil
}

func loadMygoConfig(path string) (*mygoConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var cfg mygoConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if strings.TrimSpace(cfg.Name) == "" || strings.TrimSpace(cfg.Slug) == "" || strings.TrimSpace(cfg.Identifier) == "" || strings.TrimSpace(cfg.Version) == "" {
		return nil, fmt.Errorf("%s is missing required fields (name, slug, identifier, version)", path)
	}
	return &cfg, nil
}

func collectStagedFiles(stage, requiredExe string) ([]stagedFile, int64, error) {
	entries, err := os.ReadDir(stage)
	if err != nil {
		return nil, 0, fmt.Errorf("read stage directory %s: %w", stage, err)
	}
	var files []stagedFile
	var totalBytes int64
	foundExe := false
	for _, entry := range entries {
		name := entry.Name()
		if shouldExcludeFromInstaller(name) {
			continue
		}
		fullPath := filepath.Join(stage, name)
		isDir := entry.IsDir()
		if !isDir && strings.EqualFold(name, requiredExe) {
			foundExe = true
		}
		files = append(files, stagedFile{Path: fullPath, IsDir: isDir})
		size, err := pathSizeBytes(fullPath)
		if err != nil {
			return nil, 0, fmt.Errorf("stat %s: %w", fullPath, err)
		}
		totalBytes += size
	}
	if !foundExe {
		return nil, 0, fmt.Errorf("expected executable %q not found in %s", requiredExe, stage)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, totalBytes, nil
}

func pathSizeBytes(root string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		return nil
	})
	return total, err
}

// writeUTF8BOM 以带 UTF-8 BOM 的编码写入 NSIS 脚本，避免 Windows 下 makensis 按本地 ANSI 代码页误读非 ASCII 字符。
func writeUTF8BOM(path, content string) error {
	data := make([]byte, 0, 3+len(content))
	data = append(data, 0xEF, 0xBB, 0xBF)
	data = append(data, content...)
	return os.WriteFile(path, data, 0o644)
}

// findMakensis 自动探测系统安装的 NSIS 或本地 mygo 缓存目录中的 makensis。
func findMakensis() string {
	if p, err := exec.LookPath("makensis"); err == nil {
		return p
	}
	if runtime.GOOS != "windows" {
		return ""
	}
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		if base := os.Getenv(env); base != "" {
			candidate := filepath.Join(base, "NSIS", "makensis.exe")
			if isRegularFile(candidate) {
				return candidate
			}
		}
	}
	if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
		matches, _ := filepath.Glob(filepath.Join(localAppData, "mygo", "nsis-*", "makensis.exe"))
		sort.Sort(sort.Reverse(sort.StringSlice(matches)))
		for _, m := range matches {
			if isRegularFile(m) {
				return m
			}
		}
	}
	return ""
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
