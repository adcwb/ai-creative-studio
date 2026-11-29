package architecture_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const modulePrefix = "github.com/adcwb/ai-creative-studio/backend/"

func walkNonTestGoFiles(t *testing.T, root string, fn func(path, rel, pkgDir string, imports []string)) {
	t.Helper()
	if _, err := os.Stat(root); os.IsNotExist(err) {
		return
	}
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		pkgDir := filepath.ToSlash(filepath.Dir(path))
		imports := make([]string, 0, len(f.Imports))
		for _, spec := range f.Imports {
			dep, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			imports = append(imports, dep)
		}
		fn(path, rel, pkgDir, imports)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func isThirdPartyImport(dep string) bool {
	first, _, _ := strings.Cut(dep, "/")
	return strings.Contains(first, ".")
}

func hasPrefixOrEqual(dep, target string) bool {
	return dep == target || strings.HasPrefix(dep, target+"/")
}

func TestLegacyPackagesRemoved(t *testing.T) {
	forbiddenPaths := []string{
		filepath.Join("..", "application"),
		filepath.Join("..", "modules"),
		filepath.Join("..", "persistence"),
		filepath.Join("..", "bootstrap"),
		filepath.Join("..", "..", "cmd", "backup"),
		filepath.Join("..", "..", "cmd", "blob-migrate"),
		filepath.Join("..", "..", "cmd", "bootstrap-user"),
		filepath.Join("..", "..", "cmd", "budget"),
		filepath.Join("..", "..", "cmd", "model-key-rotate"),
		filepath.Join("..", "..", "cmd", "store-migrate"),
		filepath.Join("..", "..", "..", "api", "openapi.json"),
	}
	for _, p := range forbiddenPaths {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("legacy artifact must not exist: %s", p)
		} else if !os.IsNotExist(err) {
			t.Errorf("unexpected stat error for %s: %v", p, err)
		}
	}
}

func TestDomainLayerPureStdlib(t *testing.T) {
	root := filepath.Join("..", "domain")
	forbiddenStdlib := []string{"net", "os", "database/sql", "syscall", "io/fs", "unsafe"}
	walkNonTestGoFiles(t, root, func(path, rel, _ string, imports []string) {
		for _, dep := range imports {
			if isThirdPartyImport(dep) || strings.HasPrefix(dep, modulePrefix+"internal/") {
				t.Errorf("domain/%s imports forbidden non-stdlib package %s", rel, dep)
				continue
			}
			for _, bad := range forbiddenStdlib {
				if hasPrefixOrEqual(dep, bad) {
					t.Errorf("domain/%s imports forbidden stdlib I/O package %s", rel, dep)
				}
			}
		}
	})
}

func TestAppLayerCleanUseCases(t *testing.T) {
	root := filepath.Join("..", "app")
	forbiddenStdlib := []string{"net", "database/sql", "os/exec", "syscall", "unsafe"}
	allowedDomainPrefix := modulePrefix + "internal/domain/"
	walkNonTestGoFiles(t, root, func(path, rel, _ string, imports []string) {
		for _, dep := range imports {
			for _, bad := range forbiddenStdlib {
				if hasPrefixOrEqual(dep, bad) {
					t.Errorf("app/%s imports forbidden stdlib package %s", rel, dep)
				}
			}
			if isThirdPartyImport(dep) {
				if !strings.HasPrefix(dep, allowedDomainPrefix) {
					t.Errorf("app/%s imports forbidden non-domain package %s", rel, dep)
				}
			}
		}
	})
}

func TestInfraLayerBoundaries(t *testing.T) {
	root := filepath.Join("..", "infra")
	walkNonTestGoFiles(t, root, func(path, rel, _ string, imports []string) {
		for _, dep := range imports {
			if hasPrefixOrEqual(dep, modulePrefix+"internal/transport") || hasPrefixOrEqual(dep, modulePrefix+"cmd") {
				t.Errorf("infra/%s imports forbidden upper layer %s", rel, dep)
			}
		}
	})
}

func TestTransportLayerBoundaries(t *testing.T) {
	root := filepath.Join("..", "transport")
	walkNonTestGoFiles(t, root, func(path, rel, _ string, imports []string) {
		for _, dep := range imports {
			if hasPrefixOrEqual(dep, modulePrefix+"internal/infra") ||
				hasPrefixOrEqual(dep, modulePrefix+"cmd") ||
				hasPrefixOrEqual(dep, "database/sql") ||
				hasPrefixOrEqual(dep, "github.com/jackc/pgx") {
				t.Errorf("transport/%s imports forbidden infrastructure dependency %s", rel, dep)
			}
		}
	})
}

func TestPlatformLayerBoundaries(t *testing.T) {
	root := filepath.Join("..", "platform")
	walkNonTestGoFiles(t, root, func(path, rel, _ string, imports []string) {
		for _, dep := range imports {
			if hasPrefixOrEqual(dep, modulePrefix+"internal/domain") ||
				hasPrefixOrEqual(dep, modulePrefix+"internal/app") ||
				hasPrefixOrEqual(dep, modulePrefix+"internal/infra") ||
				hasPrefixOrEqual(dep, modulePrefix+"internal/transport") ||
				hasPrefixOrEqual(dep, modulePrefix+"cmd") {
				t.Errorf("platform/%s imports forbidden layer %s", rel, dep)
			}
		}
	})
}

func TestPackageFileCountCap(t *testing.T) {
	const maxFilesPerPackage = 15
	for _, layer := range []string{"domain", "app", "infra", "transport"} {
		counts := map[string]int{}
		walkNonTestGoFiles(t, filepath.Join("..", layer), func(_, _, pkgDir string, _ []string) {
			counts[pkgDir]++
		})
		for pkgDir, count := range counts {
			if count > maxFilesPerPackage {
				t.Errorf("package %s has %d non-test .go files (cap is %d)", pkgDir, count, maxFilesPerPackage)
			}
		}
	}
}
