package pkg

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func containsPackage(packages []Package, name string) bool {
	for _, rp := range packages {
		if rp.Name() == name {
			return true
		}
	}
	return false
}

func TestEmptySite(t *testing.T) {
	tmpPath, err := os.MkdirTemp(os.TempDir(), "rzpmtest")
	require.NoError(t, err, "temp path should be created")
	defer os.RemoveAll(tmpPath)
	site, err := InitSite(tmpPath, true)
	require.NoError(t, err, "site should be initialized in tmpPath %s", err)
	assert.Equal(t, tmpPath, site.GetBaseDir(), "site path should be tmpPath")
	_, err = os.Stat(filepath.Join(tmpPath, "rz-pm-db"))
	assert.NoError(t, err, "rz-pm database directory should be there")
	_, err = os.Stat(filepath.Join(tmpPath, "rz-pm-db", "README.md"))
	assert.NoError(t, err, "rz-pm-db repository should be downloaded")
	_, err = os.Stat(filepath.Join(tmpPath, "rz-pm-db", "db"))
	assert.NoError(t, err, "rz-pm-db repository should be downloaded 2")
}

func TestExistingSite(t *testing.T) {
	tmpPath, err := os.MkdirTemp(os.TempDir(), "rzpmtest")
	require.Nil(t, err, "temp path should be created")
	defer os.RemoveAll(tmpPath)
	site, err := InitSite(tmpPath, true)
	require.Nil(t, err, "site should be initialized when dir is empty")
	site.Close()
	site, err = InitSite(tmpPath, true)
	assert.Nil(t, err, "site should be initialized even when dir is already initialized")
	site.Close()
	_, err = os.Stat(filepath.Join(tmpPath, "rz-pm-db", "README.md"))
	assert.Nil(t, err, "rz-pm-db repository should be downloaded")
	_, err = os.Stat(filepath.Join(tmpPath, "rz-pm-db", "db"))
	assert.Nil(t, err, "rz-pm-db repository should be downloaded 2")
}

func TestLockedSite(t *testing.T) {
	tmpPath, err := os.MkdirTemp(os.TempDir(), "rzpmtest")
	require.Nil(t, err, "temp path should be created")
	defer os.RemoveAll(tmpPath)
	// create a new site
	site, err := InitSite(tmpPath, true)
	require.Nil(t, err, "site should be initialized")
	// create a new site with the same path
	site2, err := InitSite(tmpPath, true)
	assert.True(t, errors.Is(err, ErrSiteLocked), "site should be locked when another instance is running")
	site.Close()
	// try to create a new site with the same path again
	site2, err = InitSite(tmpPath, true)
	assert.Nil(t, err, "site should be initialized after the first instance is closed")
	site2.Close()
}

func TestSiteLockReleasedOnInterrupt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("interrupt delivery differs on windows")
	}

	tmpPath, err := os.MkdirTemp(os.TempDir(), "rzpmtest")
	require.NoError(t, err, "temp path should be created")
	defer os.RemoveAll(tmpPath)

	cmd := exec.Command(os.Args[0], "-test.run=TestSiteLockReleasedOnInterruptHelper")
	cmd.Env = append(os.Environ(),
		"GO_WANT_SITELOCK_INTERRUPT_HELPER=1",
		"GO_WANT_SITELOCK_INTERRUPT_HELPER_PATH="+tmpPath,
	)
	require.NoError(t, cmd.Start())

	lockPath := filepath.Join(tmpPath, "site.lock")
	require.Eventually(t, func() bool {
		_, err := os.Stat(lockPath)
		return err == nil
	}, 5*time.Second, 100*time.Millisecond, "lock file should be created before interrupting helper")

	require.NoError(t, cmd.Process.Signal(os.Interrupt))

	err = cmd.Wait()
	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr, "helper should exit after the interrupt")

	_, err = os.Stat(lockPath)
	assert.True(t, os.IsNotExist(err), "lock file should be removed after interrupt")
}

func TestSiteLockReleasedOnInterruptHelper(t *testing.T) {
	if os.Getenv("GO_WANT_SITELOCK_INTERRUPT_HELPER") != "1" {
		return
	}

	site, err := InitSite(os.Getenv("GO_WANT_SITELOCK_INTERRUPT_HELPER_PATH"), true)
	require.NoError(t, err, "helper site should initialize")
	defer site.Close()

	select {}
}

func TestListPackages(t *testing.T) {
	tmpPath, err := os.MkdirTemp(os.TempDir(), "rzpmtest")
	require.Nil(t, err, "temp path should be created")
	defer os.RemoveAll(tmpPath)
	site, err := InitSite(tmpPath, true)
	require.Nil(t, err, "site should be initialized when dir is empty")

	packages, err := site.ListAvailablePackages()
	assert.Nil(t, err, "no errors while retrieving packages")
	assert.True(t, len(packages) > 0, "there should be at least one package in the database")
	assert.True(t, containsPackage(packages, "jsdec"), "jsdec package should be present in the database")
}

func TestGoodPackageFormat(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "package-format")
	require.NoError(t, err, "temporary file should be created")
	defer tmpFile.Close()

	tmpFile.WriteString(`name: simple
version: 0.0.1
summary: simple description
source:
  url: https://github.com/rizinorg/jsdec
  hash: 0f966e3c2c649cafa21c4466b783330c2b21baea
  build_system: meson
  build_arguments:
    - -Dstandalone=false
  directory: jsdec-0.7.0/
`)

	pkg, err := ParsePackageFile(tmpFile.Name())
	require.NoError(t, err, "no errors in parsing the above package file")
	assert.Equal(t, "simple", pkg.Name())
	assert.Equal(t, "0.0.1", pkg.Version())
	assert.Equal(t, "simple description", pkg.Summary())
	assert.Equal(t, "https://github.com/rizinorg/jsdec", pkg.Source().URL)
	assert.Equal(t, "0f966e3c2c649cafa21c4466b783330c2b21baea", pkg.Source().Hash)
	assert.Equal(t, Meson, pkg.Source().BuildSystem)
	assert.Contains(t, pkg.Source().BuildArguments, "-Dstandalone=false")
	assert.Equal(t, "jsdec-0.7.0/", pkg.Source().Directory)
}

func TestWrongPackageFormat(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "package-format")
	require.NoError(t, err, "temporary file should be created")
	defer tmpFile.Close()

	f1 := `version: 0.0.1
summary: simple description
source:
  url: https://github.com/rizinorg/jsdec/archive/refs/tags/v0.7.0.tar.gz
  hash: sha256:2b2587dd117d48b284695416a7349a21c4dd30fbe75cc5890ed74945c9b474ea
  build_system: meson
  build_arguments:
    - -Dstandalone=false
  directory: jsdec-0.7.0/
`

	f2 := `name: simple
summary: simple description
source:
  url: https://github.com/rizinorg/jsdec/archive/refs/tags/v0.7.0.tar.gz
  hash: sha256:2b2587dd117d48b284695416a7349a21c4dd30fbe75cc5890ed74945c9b474ea
  build_system: meson
  build_arguments:
    - -Dstandalone=false
  directory: jsdec-0.7.0/
`

	f3 := `name: simple
version: 0.0.1
summary: simple description
`

	f4 := `name: simple
version: 0.0.1
summary: simple description
source:
  directory: jsdec-0.7.0/
`
	f5 := `name: simple
version: 0.0.1
source:
  url: https://github.com/rizinorg/jsdec/archive/refs/tags/v0.7.0.tar.gz
  hash: sha256:2b2587dd117d48b284695416a7349a21c4dd30fbe75cc5890ed74945c9b474ea
  build_system: meson
`

	tmpFile.WriteString(f1)

	_, err = ParsePackageFile(tmpFile.Name())
	require.Error(t, err, "missing name should fail parsing")
	assert.Contains(t, err.Error(), "name is mandatory")

	tmpFile.Truncate(0)
	//seek to start before rewriting, so no residual data from previous case stays
	tmpFile.Seek(0, 0)
	tmpFile.WriteString(f2)

	_, err = ParsePackageFile(tmpFile.Name())
	require.Error(t, err, "missing version should fail parsing")
	assert.Contains(t, err.Error(), "version is mandatory")

	tmpFile.Truncate(0)
	tmpFile.Seek(0, 0)
	tmpFile.WriteString(f3)

	_, err = ParsePackageFile(tmpFile.Name())
	require.Error(t, err, "missing source should fail parsing")
	assert.Contains(t, err.Error(), "source is mandatory")

	tmpFile.Truncate(0)
	tmpFile.Seek(0, 0)
	tmpFile.WriteString(f4)

	_, err = ParsePackageFile(tmpFile.Name())
	assert.Error(t, err, "source with missing url and build_system should fail parsing")

	tmpFile.Truncate(0)
	tmpFile.Seek(0, 0)
	tmpFile.WriteString(f5)

	_, err = ParsePackageFile(tmpFile.Name())
	require.Error(t, err, "missing summary should fail parsing")
	assert.Contains(t, err.Error(), "summary is mandatory")
}

type FakePackage struct {
	myName string
}

func (fp FakePackage) Name() string {
	return fp.myName
}
func (fp FakePackage) Version() string {
	return ""
}
func (fp FakePackage) Summary() string {
	return ""
}
func (fp FakePackage) Description() string {
	return ""
}
func (fp FakePackage) Source() RizinPackageSource {
	return RizinPackageSource{}
}
func (fp FakePackage) Download(baseArtifactsPath string) error {
	return nil
}
func (fp FakePackage) Build(site Site) error {
	return nil
}
func (fp FakePackage) Install(site Site) ([]string, error) {
	return nil, nil
}
func (fp FakePackage) Uninstall(site Site) error {
	return nil
}

func TestListInstalledPackages(t *testing.T) {
	tmpPath, err := os.MkdirTemp(os.TempDir(), "rzpmtest")
	require.Nil(t, err, "temp path should be created")
	defer os.RemoveAll(tmpPath)
	site, err := InitSite(tmpPath, true)
	require.Nil(t, err, "site should be initialized when dir is empty")

	pkg := FakePackage{myName: "jsdec"}

	err = site.InstallPackage(pkg)
	require.NoError(t, err)

	packages, err := site.ListAvailablePackages()
	assert.NoError(t, err, "no errors while retrieving packages")
	assert.True(t, len(packages) > 0, "there should be at least one package in the database")

	installedPackages, err := site.ListInstalledPackages()
	assert.NoError(t, err, "no errors while retrieving installed packages")
	assert.Len(t, installedPackages, 1, "there should be just one package installed")
	assert.Equal(t, "jsdec", installedPackages[0].Name(), "jsdec package should be installed")
}
