package windows

import (
	"encoding/xml"
	"os"
	"testing"
)

type xmlNode struct {
	XMLName  xml.Name
	Attrs    []xml.Attr `xml:",any,attr"`
	Children []xmlNode  `xml:",any"`
}

func readProduct(t *testing.T) xmlNode {
	t.Helper()
	data, err := os.ReadFile("product.wxs")
	if err != nil {
		t.Fatal(err)
	}
	var root xmlNode
	if err := xml.Unmarshal(data, &root); err != nil {
		t.Fatalf("parse product.wxs: %v", err)
	}
	return root
}

func elements(node xmlNode, local string) []xmlNode {
	var found []xmlNode
	if node.XMLName.Local == local {
		found = append(found, node)
	}
	for _, child := range node.Children {
		found = append(found, elements(child, local)...)
	}
	return found
}

func attr(node xmlNode, name string) string {
	for _, attr := range node.Attrs {
		if attr.Name.Local == name {
			return attr.Value
		}
	}
	return ""
}

func oneElement(t *testing.T, root xmlNode, name string) xmlNode {
	t.Helper()
	matches := elements(root, name)
	if len(matches) != 1 {
		t.Fatalf("got %d <%s> elements, want exactly one", len(matches), name)
	}
	return matches[0]
}

func TestMSIIsPerUserX64WithStableUpgradeIdentity(t *testing.T) {
	root := readProduct(t)
	product := oneElement(t, root, "Product")
	if got := attr(product, "Version"); got != "$(var.ProductVersion)" {
		t.Fatalf("Product Version = %q", got)
	}
	if got := attr(product, "UpgradeCode"); got != "A8B5D91C-B023-4DAB-B404-4AF0CBFE888D" {
		t.Fatalf("Product UpgradeCode = %q, want a stable GUID", got)
	}
	pkg := oneElement(t, root, "Package")
	for name, want := range map[string]string{
		"InstallScope":      "perUser",
		"InstallPrivileges": "limited",
		"Platform":          "x64",
	} {
		if got := attr(pkg, name); got != want {
			t.Errorf("Package %s = %q, want %q", name, got, want)
		}
	}
	upgrade := oneElement(t, root, "MajorUpgrade")
	if got := attr(upgrade, "Schedule"); got != "afterInstallInitialize" {
		t.Errorf("MajorUpgrade Schedule = %q, want afterInstallInitialize for rollback", got)
	}
	if got := attr(upgrade, "AllowSameVersionUpgrades"); got != "yes" {
		t.Errorf("MajorUpgrade AllowSameVersionUpgrades = %q, want yes", got)
	}
}

func TestMSIInstallsCLIAndDesktopBinariesOnUserPath(t *testing.T) {
	root := readProduct(t)
	files := elements(root, "File")
	if len(files) != 2 {
		t.Fatalf("got %d File elements, want CLI and desktop binaries", len(files))
	}
	for id, source := range map[string]string{
		"FoxxyCodeExecutable":        "$(var.SourceDir)\\foxxycode.exe",
		"FoxxyCodeDesktopExecutable": "$(var.SourceDir)\\foxxycode-desktop.exe",
	} {
		found := false
		for _, file := range files {
			if attr(file, "Id") == id {
				found = true
				if got := attr(file, "Source"); got != source {
					t.Errorf("File %s Source = %q, want %q", id, got, source)
				}
			}
		}
		if !found {
			t.Errorf("File %s not found", id)
		}
	}
	environment := oneElement(t, root, "Environment")
	for name, want := range map[string]string{
		"Name":      "Path",
		"Action":    "set",
		"Part":      "first",
		"Permanent": "no",
		"System":    "no",
		"Value":     "[INSTALLFOLDER]",
	} {
		if got := attr(environment, name); got != want {
			t.Errorf("Environment %s = %q, want %q", name, got, want)
		}
	}
}

func TestMSIApplicationComponentHasPerUserKeyPathAndFolderCleanup(t *testing.T) {
	root := readProduct(t)
	var application xmlNode
	for _, component := range elements(root, "Component") {
		if attr(component, "Id") == "Application" {
			application = component
		}
	}
	if application.XMLName.Local == "" {
		t.Fatal("Application component not found")
	}
	registry := oneElement(t, application, "RegistryValue")
	if got := attr(registry, "Root"); got != "HKCU" {
		t.Errorf("Application RegistryValue Root = %q, want HKCU", got)
	}
	if got := attr(registry, "KeyPath"); got != "yes" {
		t.Errorf("Application RegistryValue KeyPath = %q, want yes", got)
	}
	folders := elements(application, "RemoveFolder")
	if len(folders) != 2 {
		t.Fatalf("Application has %d RemoveFolder elements, want install and parent cleanup", len(folders))
	}
	for _, folder := range folders {
		if got := attr(folder, "On"); got != "uninstall" {
			t.Errorf("RemoveFolder %s On = %q, want uninstall", attr(folder, "Id"), got)
		}
	}
}

func TestMSIStartMenuShortcutLaunchesInstalledBinary(t *testing.T) {
	root := readProduct(t)
	shortcut := oneElement(t, root, "Shortcut")
	if got := attr(shortcut, "Target"); got != "[#FoxxyCodeDesktopExecutable]" {
		t.Errorf("Shortcut Target = %q, want installed foxxycode-desktop.exe", got)
	}
	if got := attr(shortcut, "WorkingDirectory"); got != "ProjectsFolder" {
		t.Errorf("Shortcut WorkingDirectory = %q", got)
	}
	for _, dir := range elements(root, "Directory") {
		if attr(dir, "Id") == "PersonalFolder" {
			for _, child := range dir.Children {
				if attr(child, "Id") == "ProjectsFolder" && attr(child, "Name") == "FoxxyCode" {
					return
				}
			}
		}
	}
	t.Error("shortcut must start in Documents/FoxxyCode, outside the installed binaries")
}
