package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// installerLang 定义 NSIS 安装程序支持的一门界面语言及其自定义词条。
type installerLang struct {
	MUI             string // NSIS MUI_LANGUAGE 名称，例如 "SimpChinese"
	DesktopShortcut string // 完成页“创建桌面快捷方式”复选框文本
	AppRunning      string // 检测到程序正在运行时的确认提示（%s 替换为应用显示名）
	AppStuck        string // 无法关闭正在运行程序时的错误提示（%s 替换为应用显示名）
}

// supportedInstallerLangs 按回退优先级列出安装程序支持的 11 种界面语言。
// English 排在第一位，作为未内置系统语言的兜底回退语言；其余语言按系统 UI 语言自动匹配。
var supportedInstallerLangs = []installerLang{
	{
		MUI:             "English",
		DesktopShortcut: "Create a desktop shortcut",
		AppRunning:      "%s is currently running. Close it to continue?",
		AppStuck:        "%s is still running. Please quit it manually and try again.",
	},
	{
		MUI:             "SimpChinese",
		DesktopShortcut: "创建桌面快捷方式",
		AppRunning:      "%s 正在运行，是否立即关闭以继续？",
		AppStuck:        "%s 仍在运行，请手动退出后再试。",
	},
	{
		MUI:             "TradChinese",
		DesktopShortcut: "建立桌面捷徑",
		AppRunning:      "%s 正在執行，是否立即關閉以繼續？",
		AppStuck:        "%s 仍在執行，請手動結束後再試。",
	},
	{
		MUI:             "Japanese",
		DesktopShortcut: "デスクトップにショートカットを作成",
		AppRunning:      "%s が実行中です。続行するために終了しますか？",
		AppStuck:        "%s はまだ実行中です。手動で終了してからやり直してください。",
	},
	{
		MUI:             "Korean",
		DesktopShortcut: "바탕 화면에 바로 가기 만들기",
		AppRunning:      "%s이(가) 실행 중입니다. 계속하려면 종료할까요?",
		AppStuck:        "%s이(가) 여전히 실행 중입니다. 수동으로 종료한 뒤 다시 시도해 주세요.",
	},
	{
		MUI:             "German",
		DesktopShortcut: "Desktop-Verknüpfung erstellen",
		AppRunning:      "%s wird derzeit ausgeführt. Zum Fortfahren schließen?",
		AppStuck:        "%s wird noch ausgeführt. Bitte beenden Sie das Programm manuell und versuchen Sie es erneut.",
	},
	{
		MUI:             "French",
		DesktopShortcut: "Créer un raccourci sur le bureau",
		AppRunning:      "%s est en cours d'exécution. Le fermer pour continuer ?",
		AppStuck:        "%s est toujours en cours d'exécution. Veuillez le quitter manuellement puis réessayer.",
	},
	{
		MUI:             "Spanish",
		DesktopShortcut: "Crear un acceso directo en el escritorio",
		AppRunning:      "%s está en ejecución. ¿Desea cerrarlo para continuar?",
		AppStuck:        "%s sigue en ejecución. Ciérrelo manualmente e inténtelo de nuevo.",
	},
	{
		MUI:             "Portuguese",
		DesktopShortcut: "Criar atalho no ambiente de trabalho",
		AppRunning:      "%s está em execução. Fechar para continuar?",
		AppStuck:        "%s ainda está em execução. Feche-o manualmente e tente novamente.",
	},
	{
		MUI:             "PortugueseBR",
		DesktopShortcut: "Criar atalho na área de trabalho",
		AppRunning:      "%s está em execução. Fechar para continuar?",
		AppStuck:        "%s ainda está em execução. Feche-o manualmente e tente novamente.",
	},
	{
		MUI:             "Russian",
		DesktopShortcut: "Создать ярлык на рабочем столе",
		AppRunning:      "%s сейчас запущено. Закрыть его, чтобы продолжить?",
		AppStuck:        "%s всё ещё запущено. Закройте его вручную и повторите попытку.",
	},
}

// scriptParams 汇总生成 NSIS 安装脚本所需的全部元数据与文件清单。
type scriptParams struct {
	AppName        string       // 展示给用户的应用名称（标题、快捷方式、控制面板）
	InstallDirName string       // 默认安装目录文件夹名（用于 D:\Program Files\<dir> 与 C:\Program Files\<dir>）
	LegacyDirNames []string     // 兼容的旧版安装目录名（原地覆盖时不重复嵌套）
	Identifier     string       // 唯一应用标识，用于 Uninstall 注册表键名与开机自启键名
	Version        string       // 应用版本号，例如 "3.1.0"
	Publisher      string       // 发布者名称
	Copyright      string       // 版权声明
	ExeName        string       // 主可执行文件名，例如 "FFXIV Explorer.exe"
	OutFile        string       // 输出安装程序完整路径
	IconPath       string       // 可选：安装/卸载程序 .ico 路径
	Files          []stagedFile // 待打包进安装包的文件和子目录列表
	EstimatedKB    int64        // 预估安装大小（KB），用于 Windows 设置 -> 应用展示
}

type stagedFile struct {
	Path  string
	IsDir bool
}

// closeAppPS1 在安装/卸载前优雅关闭运行于指定目录下的目标应用进程；
// 使用 CIM 读取 ExecutablePath 以同时兼容 32/64 位与 ARM64 进程。
const closeAppPS1 = `$ErrorActionPreference = 'SilentlyContinue'
$dir = $env:XIV_APP_DIR.TrimEnd('\') + '\'
$installer = (Get-CimInstance Win32_Process -Filter "ProcessId=$PID").ParentProcessId
function Get-AppProcess {
	@(Get-CimInstance Win32_Process | Where-Object {
		$_.ExecutablePath -and $_.ProcessId -ne $PID -and $_.ProcessId -ne $installer -and $_.ExecutablePath.StartsWith($dir, [StringComparison]::OrdinalIgnoreCase)
	} | ForEach-Object { Get-Process -Id $_.ProcessId })
}
$running = Get-AppProcess
if ($running.Count -eq 0) { exit 0 }
if ($env:XIV_APP_CHECK -eq '1') { exit 2 }
foreach ($p in $running) { [void]$p.CloseMainWindow() }
$deadline = (Get-Date).AddSeconds(10)
foreach ($p in $running) {
	$left = [int]($deadline - (Get-Date)).TotalMilliseconds
	if ($left -lt 0) { $left = 0 }
	[void]$p.WaitForExit($left)
}
$running = @(Get-AppProcess)
if ($running.Count -eq 0) { exit 0 }
$running | Stop-Process -Force
$deadline = (Get-Date).AddSeconds(10)
foreach ($p in $running) {
	$left = [int]($deadline - (Get-Date)).TotalMilliseconds
	if ($left -lt 0) { $left = 0 }
	[void]$p.WaitForExit($left)
}
if (@(Get-AppProcess).Count -gt 0) { exit 1 }
exit 0
`

// buildNSISScript 根据构建参数生成完整的 Unicode 多语言 NSIS 脚本。
func buildNSISScript(p scriptParams) (string, error) {
	if strings.TrimSpace(p.AppName) == "" {
		return "", fmt.Errorf("app name is required")
	}
	if strings.TrimSpace(p.InstallDirName) == "" {
		p.InstallDirName = p.AppName
	}
	if strings.TrimSpace(p.Identifier) == "" {
		return "", fmt.Errorf("identifier is required")
	}
	if strings.TrimSpace(p.ExeName) == "" {
		return "", fmt.Errorf("executable name is required")
	}
	if strings.TrimSpace(p.OutFile) == "" {
		return "", fmt.Errorf("output file path is required")
	}

	uninstallKey := `Software\Microsoft\Windows\CurrentVersion\Uninstall\` + p.Identifier
	shortcutFile := sanitizeShortcutName(p.AppName) + ".lnk"

	var filesSection strings.Builder
	for _, f := range p.Files {
		if f.IsDir {
			fmt.Fprintf(&filesSection, "  File /r %s\n", nsisString(f.Path))
		} else {
			fmt.Fprintf(&filesSection, "  File %s\n", nsisString(f.Path))
		}
	}

	var iconBlock strings.Builder
	if strings.TrimSpace(p.IconPath) != "" {
		fmt.Fprintf(&iconBlock, "!define MUI_ICON %s\n!define MUI_UNICON %s\n", nsisString(p.IconPath), nsisString(p.IconPath))
	}

	var b strings.Builder
	b.WriteString("Unicode true\n")
	b.WriteString("ManifestDPIAware true\n")
	b.WriteString("SetCompressor /SOLID lzma\n")
	b.WriteString(nsisNameCommand(p.AppName) + "\n")
	b.WriteString("OutFile " + nsisString(p.OutFile) + "\n")
	// 声明默认 InstallDir 使目录页“浏览”自动追加应用子目录名；实际默认路径由 .onInit 动态决策
	b.WriteString("InstallDir \"C:\\Program Files\\" + nsisEscape(p.InstallDirName) + "\"\n")
	b.WriteString("RequestExecutionLevel admin\n")
	b.WriteString("BrandingText \" \"\n")
	b.WriteString(iconBlock.String())

	// 完成页配置：提供非提权启动应用与创建桌面快捷方式两个选项
	b.WriteString("!define MUI_FINISHPAGE_RUN\n")
	b.WriteString("!define MUI_FINISHPAGE_RUN_FUNCTION LaunchApp\n")
	b.WriteString("!define MUI_FINISHPAGE_SHOWREADME\n")
	b.WriteString("!define MUI_FINISHPAGE_SHOWREADME_TEXT \"$(STR_DESKTOP_SHORTCUT)\"\n")
	b.WriteString("!define MUI_FINISHPAGE_SHOWREADME_FUNCTION CreateDesktopShortcut\n")

	b.WriteString("!include \"MUI2.nsh\"\n")
	b.WriteString("!include \"LogicLib.nsh\"\n")
	b.WriteString("!include \"FileFunc.nsh\"\n")
	b.WriteString("!include \"x64.nsh\"\n")

	// 安装与卸载向导页面
	b.WriteString("!insertmacro MUI_PAGE_DIRECTORY\n")
	b.WriteString("!insertmacro MUI_PAGE_INSTFILES\n")
	b.WriteString("!insertmacro MUI_PAGE_FINISH\n")
	b.WriteString("!insertmacro MUI_UNPAGE_CONFIRM\n")
	b.WriteString("!insertmacro MUI_UNPAGE_INSTFILES\n")

	// 声明所有受支持的界面语言及自定义多语言字符串
	b.WriteString(renderLanguages(p.AppName))

	// 文件版本元数据（放在 MUI_LANGUAGE 之后，保证 ${LANG_ENGLISH} 已定义）
	b.WriteString(renderVersionInfo(p))

	// 全局变量：记住检测到的旧安装路径，便于 OwnFolder 避免原地覆盖时重复套娃
	b.WriteString("Var ExistingInstallDir\n\n")

	// 安装与卸载共享的地区语言精确修正宏
	b.WriteString(renderSelectUILanguageMacro())

	// 默认安装路径决策（命令行 /D= > 既有安装位置 > D:\Program Files\<AppName> > C:\Program Files\<AppName>）
	b.WriteString(renderResolveInstallDirFunc(p, uninstallKey))

	// 防止用户选到含其他文件的公共父目录导致卸载误删
	b.WriteString(renderOwnFolderFunc(p))

	// 优雅关闭运行中的应用（安装端 + 卸载端）
	b.WriteString(renderCloseAppFuncs())

	// 初始化回调
	b.WriteString(`Function .onInit
  !insertmacro SelectUILanguage
  Call ResolveDefaultInstallDir
FunctionEnd

Function un.onInit
  !insertmacro SelectUILanguage
  ${If} ${RunningX64}
    SetRegView 64
  ${Else}
    SetRegView 32
  ${EndIf}
FunctionEnd

`)

	// 安装主段
	b.WriteString("Section\n")
	b.WriteString("  Call OwnFolder\n")
	b.WriteString("  Push \"$INSTDIR\"\n")
	b.WriteString("  Call CloseApp\n")
	b.WriteString("  SetOutPath \"$INSTDIR\"\n")
	b.WriteString(filesSection.String())
	b.WriteString("  WriteUninstaller \"$INSTDIR\\Uninstall.exe\"\n")
	// 先清理旧版 per-user 安装可能留在当前用户开始菜单的重复快捷方式，再创建所有用户开始菜单快捷方式
	b.WriteString("  SetShellVarContext current\n")
	b.WriteString("  Delete \"$SMPROGRAMS\\" + nsisEscape(shortcutFile) + "\"\n")
	b.WriteString("  SetShellVarContext all\n")
	b.WriteString("  CreateShortCut \"$SMPROGRAMS\\" + nsisEscape(shortcutFile) + "\" \"$INSTDIR\\" + nsisEscape(p.ExeName) + "\"\n")
	b.WriteString(renderUninstallRegistryWrite(p, uninstallKey))
	b.WriteString("SectionEnd\n\n")

	// 完成页回调：以普通桌面用户权限启动应用（避免管理员权限导致拖拽失效）
	b.WriteString("Function LaunchApp\n")
	b.WriteString("  Exec '\"$WINDIR\\explorer.exe\" \"$INSTDIR\\" + nsisEscape(p.ExeName) + "\"'\n")
	b.WriteString("FunctionEnd\n\n")

	// 完成页回调：创建桌面快捷方式（静默安装 /S 不触发），并顺手清理旧版当前用户桌面重复快捷方式
	b.WriteString("Function CreateDesktopShortcut\n")
	b.WriteString("  SetShellVarContext current\n")
	b.WriteString("  Delete \"$DESKTOP\\" + nsisEscape(shortcutFile) + "\"\n")
	b.WriteString("  SetShellVarContext all\n")
	b.WriteString("  SetOutPath \"$INSTDIR\"\n")
	b.WriteString("  CreateShortCut \"$DESKTOP\\" + nsisEscape(shortcutFile) + "\" \"$INSTDIR\\" + nsisEscape(p.ExeName) + "\"\n")
	b.WriteString("FunctionEnd\n\n")

	// 卸载快捷方式辅助函数（带 5 秒重试，应对 Explorer 暂时占用句柄）
	b.WriteString(`Function un.DeleteShortcut
  Exch $0
  Push $1
  StrCpy $1 50
  retry:
    ClearErrors
    Delete $0
    IfErrors 0 done
    IntOp $1 $1 - 1
    IntCmp $1 0 done
    Sleep 100
    Goto retry
  done:
  Pop $1
  Pop $0
FunctionEnd

`)

	// 卸载主段
	b.WriteString("Section \"Uninstall\"\n")
	b.WriteString("  Push \"$INSTDIR\"\n")
	b.WriteString("  Call un.CloseApp\n")
	b.WriteString("  SetShellVarContext all\n")
	b.WriteString("  Push \"$SMPROGRAMS\\" + nsisEscape(shortcutFile) + "\"\n")
	b.WriteString("  Call un.DeleteShortcut\n")
	b.WriteString("  Push \"$DESKTOP\\" + nsisEscape(shortcutFile) + "\"\n")
	b.WriteString("  Call un.DeleteShortcut\n")
	b.WriteString("  SetShellVarContext current\n")
	b.WriteString("  Push \"$SMPROGRAMS\\" + nsisEscape(shortcutFile) + "\"\n")
	b.WriteString("  Call un.DeleteShortcut\n")
	b.WriteString("  Push \"$DESKTOP\\" + nsisEscape(shortcutFile) + "\"\n")
	b.WriteString("  Call un.DeleteShortcut\n")
	b.WriteString(renderRegistryCleanup(p.Identifier, uninstallKey))
	b.WriteString("  RMDir /r \"$INSTDIR\"\n")
	b.WriteString("SectionEnd\n")

	return b.String(), nil
}

func renderLanguages(appName string) string {
	var macros, stringsBuf strings.Builder
	for _, lang := range supportedInstallerLangs {
		fmt.Fprintf(&macros, "!insertmacro MUI_LANGUAGE %s\n", nsisString(lang.MUI))
		langConst := "${LANG_" + strings.ToUpper(lang.MUI) + "}"
		fmt.Fprintf(&stringsBuf, "LangString STR_DESKTOP_SHORTCUT %s %s\n", langConst, nsisString(lang.DesktopShortcut))
		fmt.Fprintf(&stringsBuf, "LangString STR_APP_RUNNING %s %s\n", langConst, nsisString(fmt.Sprintf(lang.AppRunning, appName)))
		fmt.Fprintf(&stringsBuf, "LangString STR_APP_STUCK %s %s\n", langConst, nsisString(fmt.Sprintf(lang.AppStuck, appName)))
	}
	return macros.String() + stringsBuf.String() + "\n"
}

func renderVersionInfo(p scriptParams) string {
	var b strings.Builder
	quad := formatWindowsQuadVersion(p.Version)
	fmt.Fprintf(&b, "VIProductVersion %s\n", nsisString(quad))
	fmt.Fprintf(&b, "VIFileVersion %s\n", nsisString(quad))
	fmt.Fprintf(&b, "VIAddVersionKey /LANG=${LANG_ENGLISH} \"ProductName\" %s\n", nsisString(p.AppName))
	fmt.Fprintf(&b, "VIAddVersionKey /LANG=${LANG_ENGLISH} \"FileDescription\" %s\n", nsisString(p.AppName+" Setup"))
	fmt.Fprintf(&b, "VIAddVersionKey /LANG=${LANG_ENGLISH} \"FileVersion\" %s\n", nsisString(p.Version))
	fmt.Fprintf(&b, "VIAddVersionKey /LANG=${LANG_ENGLISH} \"ProductVersion\" %s\n", nsisString(p.Version))
	if strings.TrimSpace(p.Publisher) != "" {
		fmt.Fprintf(&b, "VIAddVersionKey /LANG=${LANG_ENGLISH} \"CompanyName\" %s\n", nsisString(p.Publisher))
	}
	if strings.TrimSpace(p.Copyright) != "" {
		fmt.Fprintf(&b, "VIAddVersionKey /LANG=${LANG_ENGLISH} \"LegalCopyright\" %s\n", nsisString(p.Copyright))
	}
	b.WriteString("\n")
	return b.String()
}

// renderSelectUILanguageMacro 在安装/卸载初始化时按 Windows 系统 UI 语言精确修正中文与葡语地区变体，
// 避免 zh-HK/zh-MO 被错误回退到简体中文，其余语言则直接由 NSIS 按系统 UI 语言自动匹配（未命中回退英语）。
func renderSelectUILanguageMacro() string {
	return `!macro SelectUILanguage
  Push $0
  System::Call 'kernel32::GetUserDefaultUILanguage() i .r0'
  ${If} $0 == 1028 ; zh-TW
  ${OrIf} $0 == 3076 ; zh-HK
  ${OrIf} $0 == 5124 ; zh-MO
    StrCpy $LANGUAGE ${LANG_TRADCHINESE}
  ${ElseIf} $0 == 2052 ; zh-CN
  ${OrIf} $0 == 4100 ; zh-SG
    StrCpy $LANGUAGE ${LANG_SIMPCHINESE}
  ${ElseIf} $0 == 2070 ; pt-PT
    StrCpy $LANGUAGE ${LANG_PORTUGUESE}
  ${ElseIf} $0 == 1046 ; pt-BR
    StrCpy $LANGUAGE ${LANG_PORTUGUESEBR}
  ${EndIf}
  Pop $0
!macroend

`
}

func renderResolveInstallDirFunc(p scriptParams, uninstallKey string) string {
	dirName := nsisEscape(p.InstallDirName)
	exeName := nsisEscape(p.ExeName)
	keyStr := nsisString(uninstallKey)
	checkExisting := func(rootKey string) string {
		return `    ReadRegStr $0 ` + rootKey + ` ` + keyStr + ` "InstallLocation"
    ${If} $0 != ""
      StrCpy $1 $0 1 -1
      ${If} $1 == "\"
        StrCpy $0 $0 -1
      ${EndIf}
      ${If} ${FileExists} "$0\` + exeName + `"
      ${OrIf} ${FileExists} "$0\Uninstall.exe"
        Goto found_existing
      ${EndIf}
    ${EndIf}`
	}
	return `Function ResolveDefaultInstallDir
  Push $0
  Push $1
  StrCpy $ExistingInstallDir ""

  ; 1. 若通过命令行 /D=... 显式指定了安装目录，则完全尊重用户传入路径
  ClearErrors
  ${GetOptions} $CMDLINE "/D=" $1
  ${IfNot} ${Errors}
    Goto restore_view
  ${EndIf}

  ; 2. 依次查询 HKLM(64/32) 与 HKCU(64/32) 的历史 InstallLocation，命中且旧程序仍在磁盘则在原位置覆盖安装
  ${If} ${RunningX64}
    SetRegView 64
` + checkExisting("HKLM") + `
  ${EndIf}

  SetRegView 32
` + checkExisting("HKLM") + `

  ${If} ${RunningX64}
    SetRegView 64
` + checkExisting("HKCU") + `
  ${EndIf}

  SetRegView 32
` + checkExisting("HKCU") + `

  ; 3. 全新安装：优先使用本地固定磁盘 D:\Program Files\<AppName>，无可用 D 盘时回退 C:\Program Files\<AppName>
  System::Call 'kernel32::GetDriveTypeW(w "D:\") i .r1'
  ${If} $1 == 3
    StrCpy $INSTDIR "D:\Program Files\` + dirName + `"
  ${Else}
    System::Call 'kernel32::GetDriveTypeW(w "C:\") i .r1'
    ${If} $1 == 3
      StrCpy $INSTDIR "C:\Program Files\` + dirName + `"
    ${Else}
      StrCpy $INSTDIR "$PROGRAMFILES64\` + dirName + `"
    ${EndIf}
  ${EndIf}
  Goto restore_view

found_existing:
  StrCpy $ExistingInstallDir $0
  StrCpy $INSTDIR $0

restore_view:
  ${If} ${RunningX64}
    SetRegView 64
  ${Else}
    SetRegView 32
  ${EndIf}
  Pop $1
  Pop $0
FunctionEnd

`
}

func renderOwnFolderFunc(p scriptParams) string {
	dirName := nsisEscape(p.InstallDirName)
	exeName := nsisEscape(p.ExeName)
	var legacyChecks strings.Builder
	for _, legacy := range p.LegacyDirNames {
		if strings.TrimSpace(legacy) == "" || strings.EqualFold(legacy, p.InstallDirName) {
			continue
		}
		fmt.Fprintf(&legacyChecks, "  StrCmp $0 %s done\n", nsisString(legacy))
	}

	return `Function OwnFolder
  Push $0
  ${If} $ExistingInstallDir != ""
    StrCmp $ExistingInstallDir $INSTDIR done
  ${EndIf}
  ; 若目标目录已包含本程序或卸载程序，视作原地覆盖安装，不再追加子目录
  ${If} ${FileExists} "$INSTDIR\` + exeName + `"
    Goto done
  ${EndIf}
  ${If} ${FileExists} "$INSTDIR\Uninstall.exe"
    Goto done
  ${EndIf}
  ${GetFileName} $INSTDIR $0
  StrCmp $0 ` + nsisString(p.InstallDirName) + ` done
` + legacyChecks.String() + `  ${DirState} $INSTDIR $0
  StrCmp $0 1 0 done
  StrCpy $INSTDIR "$INSTDIR\` + dirName + `"
  done:
  Pop $0
FunctionEnd

`
}

func renderCloseAppFuncs() string {
	var writeLines strings.Builder
	for _, line := range strings.SplitAfter(closeAppPS1, "\n") {
		if line != "" {
			writeLines.WriteString("  FileWrite $2 " + nsisString(strings.TrimSuffix(line, "\n")+"\r\n") + "\n")
		}
	}
	command := `'"$1" -NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "& ([scriptblock]::Create([IO.File]::ReadAllText($$env:XIV_APP_SCRIPT)))"'`

	var out strings.Builder
	for _, prefix := range []string{"", "un."} {
		out.WriteString(`Function ` + prefix + `CloseApp
  Exch $0
  Push $1
  Push $2
  StrCpy $1 "$WINDIR\Sysnative\WindowsPowerShell\v1.0\powershell.exe"
  IfFileExists $1 +2
  StrCpy $1 "$SYSDIR\WindowsPowerShell\v1.0\powershell.exe"
  IfFileExists $1 0 done
  InitPluginsDir
  FileOpen $2 "$PLUGINSDIR\close-app.ps1" w
` + writeLines.String() + `  FileClose $2
  System::Call 'Kernel32::SetEnvironmentVariable(t "XIV_APP_SCRIPT", t "$PLUGINSDIR\close-app.ps1")'
  System::Call 'Kernel32::SetEnvironmentVariable(t "XIV_APP_DIR", t r0)'
  IfSilent close
  System::Call 'Kernel32::SetEnvironmentVariable(t "XIV_APP_CHECK", t "1")'
  nsExec::Exec ` + command + `
  Pop $2
  System::Call 'Kernel32::SetEnvironmentVariable(t "XIV_APP_CHECK", t "")'
  StrCmp $2 "2" 0 done
  MessageBox MB_OKCANCEL|MB_ICONEXCLAMATION "$(STR_APP_RUNNING)" IDOK close
  Abort
  close:
  nsExec::Exec ` + command + `
  Pop $2
  StrCmp $2 "1" 0 done
  MessageBox MB_OK|MB_ICONSTOP "$(STR_APP_STUCK)" /SD IDOK
  SetErrorLevel 2
  Quit
  done:
  Pop $2
  Pop $1
  Pop $0
FunctionEnd

`)
	}
	return out.String()
}

func renderUninstallRegistryWrite(p scriptParams, uninstallKey string) string {
	var b strings.Builder
	key := nsisString(uninstallKey)
	// 先清理旧版 per-user (HKCU) 及 32 位视图下的卸载项，避免 Windows 设置 -> 应用中出现重复条目
	b.WriteString("  DeleteRegKey HKCU " + key + "\n")
	b.WriteString("  ${If} ${RunningX64}\n")
	b.WriteString("    SetRegView 32\n")
	b.WriteString("    DeleteRegKey HKLM " + key + "\n")
	b.WriteString("    DeleteRegKey HKCU " + key + "\n")
	b.WriteString("    SetRegView 64\n")
	b.WriteString("  ${EndIf}\n")

	writeStr := func(name, value string) {
		fmt.Fprintf(&b, "  WriteRegStr HKLM %s %s %s\n", key, nsisString(name), value)
	}
	writeStr("DisplayName", nsisString(p.AppName))
	writeStr("DisplayVersion", nsisString(p.Version))
	writeStr("DisplayIcon", `"$INSTDIR\`+nsisEscape(p.ExeName)+`"`)
	if strings.TrimSpace(p.Publisher) != "" {
		writeStr("Publisher", nsisString(p.Publisher))
	}
	writeStr("InstallLocation", `"$INSTDIR"`)
	writeStr("UninstallString", `'"$INSTDIR\Uninstall.exe"'`)
	writeStr("QuietUninstallString", `'"$INSTDIR\Uninstall.exe" /S'`)
	if p.EstimatedKB > 0 {
		fmt.Fprintf(&b, "  WriteRegDWORD HKLM %s \"EstimatedSize\" %d\n", key, p.EstimatedKB)
	}
	fmt.Fprintf(&b, "  WriteRegDWORD HKLM %s \"NoModify\" 1\n", key)
	fmt.Fprintf(&b, "  WriteRegDWORD HKLM %s \"NoRepair\" 1\n", key)
	return b.String()
}

func renderRegistryCleanup(identifier, uninstallKey string) string {
	var b strings.Builder
	key := nsisString(uninstallKey)
	b.WriteString("  DeleteRegKey HKLM " + key + "\n")
	b.WriteString("  DeleteRegKey HKCU " + key + "\n")
	b.WriteString("  ${If} ${RunningX64}\n")
	b.WriteString("    SetRegView 32\n")
	b.WriteString("    DeleteRegKey HKLM " + key + "\n")
	b.WriteString("    DeleteRegKey HKCU " + key + "\n")
	b.WriteString("    SetRegView 64\n")
	b.WriteString("  ${EndIf}\n")
	for _, runKey := range []string{
		`Software\Microsoft\Windows\CurrentVersion\Run`,
		`Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`,
	} {
		fmt.Fprintf(&b, "  DeleteRegValue HKCU %s %s\n", nsisString(runKey), nsisString(identifier))
	}
	return b.String()
}

func nsisNameCommand(name string) string {
	if !strings.Contains(name, "&") {
		return "Name " + nsisString(name)
	}
	return "Name " + nsisString(name) + " " + nsisString(strings.ReplaceAll(name, "&", "&&"))
}

func nsisEscape(s string) string {
	return strings.NewReplacer(
		`$`, `$$`,
		`"`, `$\"`,
		"\n", `$\n`,
		"\r", `$\r`,
		"\t", `$\t`,
	).Replace(s)
}

func nsisString(s string) string {
	return `"` + nsisEscape(s) + `"`
}

var invalidShortcutChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)

func sanitizeShortcutName(name string) string {
	s := strings.TrimSpace(invalidShortcutChars.ReplaceAllString(name, "-"))
	s = strings.TrimRight(s, ". ")
	if s == "" {
		return "App"
	}
	return s
}

// formatWindowsQuadVersion 将语义化版本号（如 "3.1.0" 或 "3.1.0-beta.1"）规范为 NSIS VIProductVersion 所需的四段数字。
func formatWindowsQuadVersion(ver string) string {
	core := strings.TrimPrefix(strings.TrimSpace(ver), "v")
	if idx := strings.IndexAny(core, "-+"); idx >= 0 {
		core = core[:idx]
	}
	parts := strings.Split(core, ".")
	nums := [4]int{}
	for i := 0; i < len(parts) && i < 4; i++ {
		if n, err := strconv.Atoi(strings.TrimSpace(parts[i])); err == nil && n >= 0 {
			nums[i] = n
		}
	}
	return fmt.Sprintf("%d.%d.%d.%d", nums[0], nums[1], nums[2], nums[3])
}

// shouldExcludeFromInstaller 判断产物目录中的条目是否属于安装包/归档/校验文件，避免套娃打进安装包。
func shouldExcludeFromInstaller(name string) bool {
	lower := strings.ToLower(filepath.Base(name))
	if strings.Contains(lower, "-setup-") && strings.HasSuffix(lower, ".exe") {
		return true
	}
	switch {
	case strings.HasSuffix(lower, ".zip"),
		strings.HasSuffix(lower, ".tar.gz"),
		strings.HasSuffix(lower, ".tgz"),
		lower == "sha256sums.txt":
		return true
	}
	return false
}
