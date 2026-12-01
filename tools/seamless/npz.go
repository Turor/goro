package main

// Minimal NumPy .npy/.npz reader and writer for the Blender sculpt round
// trip (sculpt.go). Only C-order, little-endian arrays of the dtypes the
// round trip uses are supported: f4, i4, i2, u1. An .npz is a zip of .npy
// members; members are written deflated and read stored or deflated
// (numpy.savez and numpy.savez_compressed both work).

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// npyArray is one decoded array; exactly one of the slices is set.
type npyArray struct {
	Shape []int
	F32   []float32
	I32   []int32
	I16   []int16
	U8    []uint8
}

func (a npyArray) len() int {
	n := 1
	for _, s := range a.Shape {
		n *= s
	}
	return n
}

func npyEncode(shape []int, data any) ([]byte, error) {
	var descr string
	var body bytes.Buffer
	switch v := data.(type) {
	case []float32:
		descr = "<f4"
		for _, f := range v {
			_ = binary.Write(&body, binary.LittleEndian, math.Float32bits(f))
		}
	case []int32:
		descr = "<i4"
		_ = binary.Write(&body, binary.LittleEndian, v)
	case []int16:
		descr = "<i2"
		_ = binary.Write(&body, binary.LittleEndian, v)
	case []uint8:
		descr = "|u1"
		body.Write(v)
	default:
		return nil, fmt.Errorf("npy: unsupported type %T", data)
	}
	dims := make([]string, len(shape))
	for i, s := range shape {
		dims[i] = strconv.Itoa(s)
	}
	sh := strings.Join(dims, ", ")
	if len(shape) == 1 {
		sh += ","
	}
	hdr := fmt.Sprintf("{'descr': '%s', 'fortran_order': False, 'shape': (%s), }", descr, sh)
	// magic(6) + version(2) + len(2) + header + '\n' padded to 64
	total := 10 + len(hdr) + 1
	pad := (64 - total%64) % 64
	hdr += strings.Repeat(" ", pad) + "\n"
	var out bytes.Buffer
	out.WriteString("\x93NUMPY")
	out.Write([]byte{1, 0})
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(hdr)))
	out.WriteString(hdr)
	out.Write(body.Bytes())
	return out.Bytes(), nil
}

var (
	reNpyDescr = regexp.MustCompile(`'descr':\s*'([^']+)'`)
	reNpyOrder = regexp.MustCompile(`'fortran_order':\s*(True|False)`)
	reNpyShape = regexp.MustCompile(`'shape':\s*\(([^)]*)\)`)
)

func npyDecode(raw []byte) (npyArray, error) {
	var a npyArray
	if len(raw) < 10 || string(raw[:6]) != "\x93NUMPY" {
		return a, fmt.Errorf("npy: bad magic")
	}
	var hl, off int
	switch raw[6] {
	case 1:
		hl, off = int(binary.LittleEndian.Uint16(raw[8:10])), 10
	case 2, 3:
		if len(raw) < 12 {
			return a, fmt.Errorf("npy: short header")
		}
		hl, off = int(binary.LittleEndian.Uint32(raw[8:12])), 12
	default:
		return a, fmt.Errorf("npy: version %d", raw[6])
	}
	if off+hl > len(raw) {
		return a, fmt.Errorf("npy: short header")
	}
	hdr := string(raw[off : off+hl])
	body := raw[off+hl:]
	d := reNpyDescr.FindStringSubmatch(hdr)
	o := reNpyOrder.FindStringSubmatch(hdr)
	s := reNpyShape.FindStringSubmatch(hdr)
	if d == nil || o == nil || s == nil {
		return a, fmt.Errorf("npy: header %q", hdr)
	}
	if o[1] == "True" {
		return a, fmt.Errorf("npy: fortran order not supported")
	}
	for _, f := range strings.Split(s[1], ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		v, err := strconv.Atoi(f)
		if err != nil {
			return a, fmt.Errorf("npy: shape %q", s[1])
		}
		a.Shape = append(a.Shape, v)
	}
	n := a.len()
	need := func(sz int) error {
		if len(body) < n*sz {
			return fmt.Errorf("npy: %d bytes for %d x %d", len(body), n, sz)
		}
		return nil
	}
	switch d[1] {
	case "<f4":
		if err := need(4); err != nil {
			return a, err
		}
		a.F32 = make([]float32, n)
		for i := range a.F32 {
			a.F32[i] = math.Float32frombits(binary.LittleEndian.Uint32(body[i*4:]))
		}
	case "<i4":
		if err := need(4); err != nil {
			return a, err
		}
		a.I32 = make([]int32, n)
		for i := range a.I32 {
			a.I32[i] = int32(binary.LittleEndian.Uint32(body[i*4:]))
		}
	case "<i2":
		if err := need(2); err != nil {
			return a, err
		}
		a.I16 = make([]int16, n)
		for i := range a.I16 {
			a.I16[i] = int16(binary.LittleEndian.Uint16(body[i*2:]))
		}
	case "|u1", "<u1", "|b1":
		if err := need(1); err != nil {
			return a, err
		}
		a.U8 = append([]uint8(nil), body[:n]...)
	default:
		return a, fmt.Errorf("npy: dtype %s not supported", d[1])
	}
	return a, nil
}

// npzWriter collects arrays and writes them as one .npz.
type npzWriter struct {
	names []string
	data  map[string][]byte
}

func (z *npzWriter) add(name string, shape []int, data any) error {
	b, err := npyEncode(shape, data)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if z.data == nil {
		z.data = map[string][]byte{}
	}
	if _, dup := z.data[name]; !dup {
		z.names = append(z.names, name)
	}
	z.data[name] = b
	return nil
}

func (z *npzWriter) write(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	for _, n := range z.names {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: n + ".npy", Method: zip.Deflate})
		if err != nil {
			f.Close()
			return err
		}
		if _, err := w.Write(z.data[n]); err != nil {
			f.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// readNPZ decodes every member of an .npz (names without ".npy").
func readNPZ(path string) (map[string]npyArray, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	out := map[string]npyArray{}
	files := append([]*zip.File(nil), zr.File...)
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	for _, f := range files {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		raw, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return nil, err
		}
		a, err := npyDecode(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		out[strings.TrimSuffix(f.Name, ".npy")] = a
	}
	return out, nil
}
