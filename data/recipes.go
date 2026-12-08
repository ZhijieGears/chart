package data

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/ZhijieGears/gearkit/go/datapack/build"
)

const npm = "https://registry.npmjs.org/"

// Recipes are the Gear's raw files (launchpad docs/platform/gears.md section 3.3): the JavaScript of Vega and
// Vega-Lite that the Gear runs in its JavaScript engine, and the fonts it measures and draws text with. Each input
// is pinned by the sha256 of the file its URL served on 2026-12-08.
func Recipes() map[string]build.Recipe {
	return map[string]build.Recipe{
		"vega": {File: &build.File{
			Name: "vega.js", Version: "6.4.0-vl6.5.0", License: "BSD-3-Clause AND ISC",
			Attribution: "Vega 6.4.0 (https://github.com/vega/vega, BSD-3-Clause) and Vega-Lite 6.5.0 (https://github.com/vega/vega-lite, BSD-3-Clause) as their npm packages build them (build/vega.min.js, build/vega-lite.min.js, with the d3 modules they bundle, ISC), and the locale definitions of d3-format 3.1.3 and d3-time-format 4.1.1 (https://github.com/d3, ISC)",
			Inputs: []build.Input{
				{Name: "vega", URL: npm + "vega/-/vega-6.4.0.tgz", SHA256: "3521fb6ff68a94a40323954f0ba4484ba4014b157bfd37f89a3b063082320c42"},
				{Name: "vega-lite", URL: npm + "vega-lite/-/vega-lite-6.5.0.tgz", SHA256: "811230a6bfd2cdbfc359d0c38f624a90df86657b7f251b67be88bcc4eee32b7f"},
				{Name: "d3-format", URL: npm + "d3-format/-/d3-format-3.1.3.tgz", SHA256: "ea7eb24446771f1c68657185b831b4e0aa157b92adc5b9bb19bbe5cfcb7e30bb"},
				{Name: "d3-time-format", URL: npm + "d3-time-format/-/d3-time-format-4.1.1.tgz", SHA256: "56daddd64407ca6e6631d13e16618e17b077fbd5e2a35df6994206c6dce2650d"},
			},
			Build:  buildVega,
			SHA256: "c1a7e926049fe02abca17c01f6317a1967cda4938deaa9daffbaffe716014112",
		}},
		"liberation": {File: &build.File{
			Name: "liberation.tar", Version: "2.1.5", License: "OFL-1.1",
			Attribution: "Liberation Sans, Serif and Mono 2.1.5 (https://github.com/liberationfonts/liberation-fonts, SIL Open Font License 1.1; Digitized data copyright (c) 2010 Google Corporation with Reserved Font Arimo, Tinos and Cousine; Copyright (c) 2012 Red Hat, Inc. with Reserved Font Name Liberation)",
			Inputs: []build.Input{{
				Name: "fonts", URL: "https://github.com/liberationfonts/liberation-fonts/files/7261482/liberation-fonts-ttf-2.1.5.tar.gz",
				SHA256: "7191c669bf38899f73a2094ed00f7b800553364f90e2637010a69c0e268f25d0",
			}},
			Build: func(in map[string]string, out string) error {
				return fontTar(in["fonts"], out, func(name string) bool {
					return path.Ext(name) == ".ttf" || path.Base(name) == "LICENSE"
				})
			},
			SHA256: "3c6d7ca85d408008be1646eee1065657ca5c2a7296abcce613b12b9a03789f99",
		}},
		"noto-sans-cjk-sc": {File: &build.File{
			Name: "noto-sans-cjk-sc.tar", Version: "2.004", License: "OFL-1.1",
			Attribution: "Noto Sans CJK SC Regular 2.004 (https://github.com/notofonts/noto-cjk, SIL Open Font License 1.1; Copyright 2014-2021 Adobe (http://www.adobe.com/), with Reserved Font Name 'Source')",
			Inputs: []build.Input{
				{Name: "regular", URL: "https://raw.githubusercontent.com/notofonts/noto-cjk/Sans2.004/Sans/OTF/SimplifiedChinese/NotoSansCJKsc-Regular.otf", SHA256: "2c76254f6fc379fddfce0a7e84fb5385bb135d3e399294f6eeb6680d0365b74b"},
				{Name: "license", URL: "https://raw.githubusercontent.com/notofonts/noto-cjk/Sans2.004/LICENSE", SHA256: "6a73f9541c2de74158c0e7cf6b0a58ef774f5a780bf191f2d7ec9cc53efe2bf2"},
			},
			Build: func(in map[string]string, out string) error {
				return writeTar(out, map[string]string{"NotoSansCJKsc-Regular.otf": in["regular"], "LICENSE": in["license"]})
			},
			SHA256: "19c3fe5d17002489af87abe950564550506c49a56887a7ba7b28c6f4452cfcb2",
		}},
		"noto-sans-arabic": {File: &build.File{
			Name: "noto-sans-arabic.tar", Version: "2.013", License: "OFL-1.1",
			Attribution: "Noto Sans Arabic 2.013, Regular and Bold (https://github.com/notofonts/arabic, SIL Open Font License 1.1; Copyright 2022 The Noto Project Authors)",
			Inputs: []build.Input{{
				Name: "zip", URL: "https://github.com/notofonts/arabic/releases/download/NotoSansArabic-v2.013/NotoSansArabic-v2.013.zip",
				SHA256: "1301aceaea84c501cf2e6dcfb3182e2328c8eae5725817fcb239672bda7154f1",
			}},
			Build: func(in map[string]string, out string) error {
				return zipTar(in["zip"], out, map[string]string{
					"NotoSansArabic/unhinted/ttf/NotoSansArabic-Regular.ttf": "NotoSansArabic-Regular.ttf",
					"NotoSansArabic/unhinted/ttf/NotoSansArabic-Bold.ttf":    "NotoSansArabic-Bold.ttf",
					"OFL.txt": "LICENSE",
				})
			},
			SHA256: "9cf8771173e3da9f843f1a277520ac62953567a6c4b1350df862f129d41f1078",
		}},
		"noto-sans-hebrew": {File: &build.File{
			Name: "noto-sans-hebrew.tar", Version: "3.001", License: "OFL-1.1",
			Attribution: "Noto Sans Hebrew 3.001, Regular and Bold (https://github.com/notofonts/hebrew, SIL Open Font License 1.1; Copyright 2022 The Noto Project Authors)",
			Inputs: []build.Input{{
				Name: "zip", URL: "https://github.com/notofonts/hebrew/releases/download/NotoSansHebrew-v3.001/NotoSansHebrew-v3.001.zip",
				SHA256: "df0a71814b4e63644cf40fcc4529111b61266b7a2dafbe95068b29a7520cc3cb",
			}},
			Build: func(in map[string]string, out string) error {
				return zipTar(in["zip"], out, map[string]string{
					"NotoSansHebrew/unhinted/ttf/NotoSansHebrew-Regular.ttf": "NotoSansHebrew-Regular.ttf",
					"NotoSansHebrew/unhinted/ttf/NotoSansHebrew-Bold.ttf":    "NotoSansHebrew-Bold.ttf",
					"OFL.txt": "LICENSE",
				})
			},
			SHA256: "80fdb85b408437e2c14ca60351b99e02fccaff3ebe8f9c4fc64a1956753b6f71",
		}},
	}
}

// buildVega writes vega.js: the UMD bundles of Vega 6.4.0 and Vega-Lite 6.5.0, which define the globals vega and
// vegaLite, and globalThis.vegaLocales, the locale definitions of d3-format 3.1.3 and d3-time-format 4.1.1 by name.
func buildVega(in map[string]string, out string) error {
	vega, err := tgzFiles(in["vega"], func(name string) bool { return name == "package/build/vega.min.js" })
	if err != nil {
		return err
	}
	vl, err := tgzFiles(in["vega-lite"], func(name string) bool { return name == "package/build/vega-lite.min.js" })
	if err != nil {
		return err
	}
	locales := map[string]map[string]json.RawMessage{"number": {}, "time": {}}
	for kind, input := range map[string]string{"number": "d3-format", "time": "d3-time-format"} {
		files, err := tgzFiles(in[input], func(name string) bool {
			return strings.HasPrefix(name, "package/locale/") && path.Ext(name) == ".json"
		})
		if err != nil {
			return err
		}
		for name, b := range files {
			var compact bytes.Buffer
			if err := json.Compact(&compact, b); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			locales[kind][strings.TrimSuffix(path.Base(name), ".json")] = compact.Bytes()
		}
	}
	// Go 1.27's encoding/json writes map keys sorted, so the bytes do not depend on the archives' order.
	l, err := json.Marshal(locales)
	if err != nil {
		return err
	}
	var b bytes.Buffer
	b.Write(vega["package/build/vega.min.js"])
	b.WriteString("\n;\n")
	b.Write(vl["package/build/vega-lite.min.js"])
	b.WriteString("\n;\nglobalThis.vegaLocales = ")
	b.Write(l)
	b.WriteString(";\n")
	return os.WriteFile(out, b.Bytes(), 0o600)
}

func tgzFiles(file string, keep func(string) bool) (map[string][]byte, error) {
	f, err := os.Open(file) //nolint:gosec // an input gearkit fetched and checked by sha256
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	r := tar.NewReader(z)
	for {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag != tar.TypeReg || !keep(h.Name) {
			continue
		}
		if out[h.Name], err = io.ReadAll(io.LimitReader(r, 64<<20)); err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: no file to keep", file)
	}
	return out, nil
}

func fontTar(file, out string, keep func(string) bool) error {
	files, err := tgzFiles(file, keep)
	if err != nil {
		return err
	}
	byBase := map[string][]byte{}
	for name, b := range files {
		byBase[path.Base(name)] = b
	}
	return writeTarBytes(out, byBase)
}

func zipTar(file, out string, names map[string]string) error {
	z, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer func() { _ = z.Close() }()
	files := map[string][]byte{}
	for _, f := range z.File {
		to, ok := names[f.Name]
		if !ok {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		b, err := io.ReadAll(io.LimitReader(r, 64<<20))
		_ = r.Close()
		if err != nil {
			return err
		}
		files[to] = b
	}
	if len(files) != len(names) {
		return fmt.Errorf("%s: %d of the %d files to keep", file, len(files), len(names))
	}
	return writeTarBytes(out, files)
}

func writeTar(out string, files map[string]string) error {
	b := map[string][]byte{}
	for name, file := range files {
		data, err := os.ReadFile(file) //nolint:gosec // an input gearkit fetched and checked by sha256
		if err != nil {
			return err
		}
		b[name] = data
	}
	return writeTarBytes(out, b)
}

// writeTarBytes writes an uncompressed ustar archive (IEEE Std 1003.1 (2017)) with the files in name order and no
// times or owners: the same inputs give the same bytes, and the Gear reads each font in place in the mapped file.
func writeTarBytes(out string, files map[string][]byte) error {
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for k := range files {
			if !yield(k) {
				return
			}
		}
	}) {
		h := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(files[name])), ModTime: time.Unix(0, 0), Format: tar.FormatUSTAR, Typeflag: tar.TypeReg}
		if err := w.WriteHeader(h); err != nil {
			return err
		}
		if _, err := w.Write(files[name]); err != nil {
			return err
		}
	}
	if err := w.Close(); err != nil {
		return err
	}
	return os.WriteFile(out, buf.Bytes(), 0o600)
}
