package main

import (
	"bytes"
	"image"
	"image/png"
	"syscall"
	"unsafe"
)

// Render the executable's large shell icon into a top-down, 32-bit DIB.
func executableIcon(path string) []byte {
	filename, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil
	}
	var icon uintptr
	syscall.NewLazyDLL("shell32.dll").NewProc("ExtractIconExW").Call(uintptr(unsafe.Pointer(filename)), 0, uintptr(unsafe.Pointer(&icon)), 0, 1)
	if icon == 0 {
		return nil
	}
	defer user.NewProc("DestroyIcon").Call(icon)
	dc, _, _ := gdi.NewProc("CreateCompatibleDC").Call(0)
	if dc == 0 {
		return nil
	}
	defer gdi.NewProc("DeleteDC").Call(dc)
	const side = 48
	info := bitmapHeader{Size: 40, Width: side, Height: -side, Planes: 1, BitCount: 32}
	var bits unsafe.Pointer
	bitmap, _, _ := gdi.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 {
		return nil
	}
	defer gdi.NewProc("DeleteObject").Call(bitmap)
	previous, _, _ := gdi.NewProc("SelectObject").Call(dc, bitmap)
	defer gdi.NewProc("SelectObject").Call(dc, previous)
	// Render against both mattes to recover coverage for alpha and legacy mask icons.
	draw := func(rop uintptr) []byte {
		if ok, _, _ := gdi.NewProc("PatBlt").Call(dc, 0, 0, side, side, rop); ok == 0 {
			return nil
		}
		if ok, _, _ := user.NewProc("DrawIconEx").Call(dc, 0, 0, icon, side, side, 0, 0, 3); ok == 0 {
			return nil
		}
		gdi.NewProc("GdiFlush").Call()
		return append([]byte(nil), unsafe.Slice((*byte)(bits), side*side*4)...)
	}
	black, white := draw(0x00000042), draw(0x00ff0062)
	if black == nil || white == nil {
		return nil
	}
	frame := image.NewRGBA(image.Rect(0, 0, side, side))
	for i := 0; i < len(black); i += 4 {
		a := byte(255 - max(0, int(white[i+1])-int(black[i+1])))
		frame.Pix[i], frame.Pix[i+1], frame.Pix[i+2], frame.Pix[i+3] = min(a, black[i+2]), min(a, black[i+1]), min(a, black[i]), a
	}
	var b bytes.Buffer
	if png.Encode(&b, frame) != nil {
		return nil
	}
	return b.Bytes()
}
