// mkwinres writes the Windows resources (icon, version info, manifest) as
// rsrc_windows_amd64.syso / rsrc_windows_arm64.syso into the package folder.
// The _windows_<arch> suffix makes Go link them only into Windows builds, so
// macOS builds are not affected. Used by build-release.sh:
//
//	go run ./tools/mkwinres 1.2.0
package main

import (
	"fmt"
	"os"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: mkwinres <version>")
		os.Exit(2)
	}
	ver := os.Args[1]

	f, err := os.Open("assets/icon.ico")
	check(err)
	icon, err := winres.LoadICO(f)
	f.Close()
	check(err)

	rs := &winres.ResourceSet{}
	check(rs.SetIcon(winres.Name("APP"), icon)) // first icon = exe/shortcut icon

	vi := version.Info{}
	vi.SetFileVersion(ver)
	vi.SetProductVersion(ver)
	for k, v := range map[string]string{
		version.CompanyName:      "Adelvo",
		version.FileDescription:  "DP Thumbnail Server",
		version.ProductName:      "DP Thumbnail Server",
		version.LegalCopyright:   "© 2026 Adelvo",
		version.OriginalFilename: "dp-thumbnail-server.exe",
		version.InternalName:     "dp-thumbnail-server",
		version.FileVersion:      ver,
		version.ProductVersion:   ver,
	} {
		check(vi.Set(0x0409, k, v))
	}
	rs.SetVersionInfo(vi)

	rs.SetManifest(winres.AppManifest{
		Identity:            winres.AssemblyIdentity{Name: "io.adelvo.dp-thumbnail-server"},
		Description:         "DP Thumbnail Server",
		Compatibility:       winres.Win10AndAbove,
		ExecutionLevel:      winres.AsInvoker,
		DPIAwareness:        winres.DPIPerMonitorV2,
		UseCommonControlsV6: true,
		LongPathAware:       true,
	})

	for _, arch := range []winres.Arch{winres.ArchAMD64, winres.ArchARM64} {
		out, err := os.Create(fmt.Sprintf("rsrc_windows_%s.syso", arch))
		check(err)
		check(rs.WriteObject(out, arch))
		check(out.Close())
	}
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "mkwinres:", err)
		os.Exit(1)
	}
}
