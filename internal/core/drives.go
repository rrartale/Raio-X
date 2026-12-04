package core

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Drive descreve uma unidade detectada.
type Drive struct {
	Letter  string `json:"letter"`
	Root    string `json:"root"`
	Label   string `json:"label"`
	FileSys string `json:"fileSystem"`
	Kind    string `json:"kind"`  // Local, Removível, Rede...
	Media   string `json:"media"` // HD, SSD ou "Tipo não identificado"
	Bus     string `json:"bus"`
	Total   int64  `json:"total"`
	Free    int64  `json:"free"`
	Used    int64  `json:"used"`
	Ready   bool   `json:"ready"`
	// Virtual: aparece como disco local, mas é criado por um programa (Google
	// Drive e outros) e não é um volume do Windows.
	Virtual   bool   `json:"virtual"`
	ReadyNote string `json:"readyNote"`
}

const ioctlStorageQueryProperty = 0x2D1400

type storagePropertyQuery struct {
	PropertyID uint32
	QueryType  uint32
	Additional [4]byte
}

type seekPenaltyDescriptor struct {
	Version           uint32
	Size              uint32
	IncursSeekPenalty byte
	_                 [3]byte
}

type storageDeviceDescriptor struct {
	Version               uint32
	Size                  uint32
	DeviceType            byte
	DeviceTypeModifier    byte
	RemovableMedia        byte
	CommandQueueing       byte
	VendorIDOffset        uint32
	ProductIDOffset       uint32
	ProductRevisionOffset uint32
	SerialNumberOffset    uint32
	BusType               uint32
	RawPropertiesLength   uint32
	Raw                   [512]byte
}

// ListDrives lista as unidades montadas com letra.
func ListDrives() ([]Drive, error) {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil, err
	}
	var out []Drive
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		letter := string(rune('A' + i))
		root := letter + `:\`
		rp, _ := windows.UTF16PtrFromString(root)
		t := windows.GetDriveType(rp)
		if t == windows.DRIVE_NO_ROOT_DIR || t == windows.DRIVE_UNKNOWN {
			continue
		}
		d := Drive{Letter: letter + ":", Root: root, Media: "Tipo não identificado"}
		switch t {
		case windows.DRIVE_FIXED:
			d.Kind = "Disco local"
		case windows.DRIVE_REMOVABLE:
			d.Kind = "Unidade removível"
		case windows.DRIVE_REMOTE:
			d.Kind = "Unidade de rede"
		case windows.DRIVE_CDROM:
			d.Kind = "Unidade óptica"
		case windows.DRIVE_RAMDISK:
			d.Kind = "Disco de RAM"
		}
		name := make([]uint16, windows.MAX_PATH+1)
		fsName := make([]uint16, windows.MAX_PATH+1)
		var serial, maxComp, flags uint32
		if err := windows.GetVolumeInformation(rp, &name[0], uint32(len(name)), &serial, &maxComp, &flags, &fsName[0], uint32(len(fsName))); err != nil {
			d.ReadyNote = "Unidade sem mídia ou indisponível"
			out = append(out, d)
			continue
		}
		d.Label = windows.UTF16ToString(name)
		d.FileSys = windows.UTF16ToString(fsName)
		var freeAvail, total, totalFree uint64
		if err := windows.GetDiskFreeSpaceEx(rp, &freeAvail, &total, &totalFree); err == nil {
			d.Total = int64(total)
			d.Free = int64(totalFree)
			d.Used = d.Total - d.Free
			d.Ready = true
		} else {
			d.ReadyNote = "Não foi possível ler a capacidade"
		}
		if d.Label == "" {
			d.Label = d.Kind
		}
		if t == windows.DRIVE_FIXED || t == windows.DRIVE_REMOVABLE {
			d.Media, d.Bus = mediaType(letter)
		}
		// Unidades "locais" criadas por programas (Google Drive e outros) não
		// têm um disco de verdade por trás: o Windows não informa o barramento.
		if t == windows.DRIVE_FIXED {
			d.Virtual = d.Bus == ""
		}
		out = append(out, d)
	}
	return out, nil
}

// mediaType consulta o Windows (IOCTL_STORAGE_QUERY_PROPERTY) para saber se a
// unidade sofre "seek penalty" (HD) ou não (SSD). Não requer administrador.
func mediaType(letter string) (string, string) {
	p, _ := windows.UTF16PtrFromString(fmt.Sprintf(`\\.\%s:`, letter))
	h, err := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return "Tipo não identificado", ""
	}
	defer windows.CloseHandle(h)

	bus := ""
	{
		q := storagePropertyQuery{PropertyID: 0, QueryType: 0}
		var desc storageDeviceDescriptor
		var ret uint32
		if err := windows.DeviceIoControl(h, ioctlStorageQueryProperty, (*byte)(unsafe.Pointer(&q)), uint32(unsafe.Sizeof(q)),
			(*byte)(unsafe.Pointer(&desc)), uint32(unsafe.Sizeof(desc)), &ret, nil); err == nil {
			bus = busName(desc.BusType)
		}
	}
	q := storagePropertyQuery{PropertyID: 7, QueryType: 0} // StorageDeviceSeekPenaltyProperty
	var sp seekPenaltyDescriptor
	var ret uint32
	if err := windows.DeviceIoControl(h, ioctlStorageQueryProperty, (*byte)(unsafe.Pointer(&q)), uint32(unsafe.Sizeof(q)),
		(*byte)(unsafe.Pointer(&sp)), uint32(unsafe.Sizeof(sp)), &ret, nil); err != nil || ret < 9 {
		return "Tipo não identificado", bus
	}
	if sp.IncursSeekPenalty != 0 {
		return "HD", bus
	}
	return "SSD", bus
}

func busName(b uint32) string {
	switch b {
	case 1:
		return "SCSI"
	case 3:
		return "ATA"
	case 7:
		return "USB"
	case 8:
		return "RAID"
	case 10:
		return "SAS"
	case 11:
		return "SATA"
	case 12:
		return "SD"
	case 13:
		return "MMC"
	case 15:
		return "Virtual"
	case 17:
		return "NVMe"
	}
	return ""
}
