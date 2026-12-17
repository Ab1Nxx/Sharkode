package peer

import (
	"encoding/binary"
	"golang.org/x/sys/windows"
	"net/netip"
	"unsafe"
)

func defaultRouter(ip netip.Addr) netip.Addr {
	get := windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetBestRoute")
	if get.Find() != nil {
		return netip.Addr{}
	}
	var row [14]uint32 // MIB_IPFORWARDROW
	result, _, _ := get.Call(0, uintptr(binary.LittleEndian.Uint32(ip.AsSlice())), uintptr(unsafe.Pointer(&row)))
	if result != 0 || row[0] != 0 || row[1] != 0 {
		return netip.Addr{}
	}
	var addr [4]byte
	binary.LittleEndian.PutUint32(addr[:], row[3])
	return netip.AddrFrom4(addr)
}
