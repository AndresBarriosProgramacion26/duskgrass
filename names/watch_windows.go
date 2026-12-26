package names

import (
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// watch tells saw each file or folder that appears below root, for as long as the program runs. It waits without using
// any time. Only a disk of the PC is watched: an open folder would keep a USB drive from being taken out.
func watch(root string, saw func(string)) bool {
	volume, err := windows.UTF16PtrFromString(filepath.VolumeName(root) + `\`)
	if err != nil || windows.GetDriveType(volume) != windows.DRIVE_FIXED {
		return false
	}
	name, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return false
	}
	h, err := windows.CreateFile(name, windows.FILE_LIST_DIRECTORY, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return false
	}
	go func() {
		defer windows.CloseHandle(h)
		buf := make([]uint32, 16<<10) // Windows wants it on a boundary of four bytes
		for {
			var n uint32
			if windows.ReadDirectoryChanges(h, (*byte)(unsafe.Pointer(&buf[0])), uint32(len(buf)*4), true,
				windows.FILE_NOTIFY_CHANGE_FILE_NAME|windows.FILE_NOTIFY_CHANGE_DIR_NAME, &n, nil, 0) != nil {
				return
			}
			// none at all means that more happened than fits; the next full reading has it
			for at := uint32(0); n > 0; {
				e := (*windows.FileNotifyInformation)(unsafe.Add(unsafe.Pointer(&buf[0]), at))
				if e.Action == windows.FILE_ACTION_ADDED || e.Action == windows.FILE_ACTION_RENAMED_NEW_NAME {
					saw(filepath.Join(root, windows.UTF16ToString(unsafe.Slice(&e.FileName, e.FileNameLength/2))))
				}
				if e.NextEntryOffset == 0 {
					break
				}
				at += e.NextEntryOffset
			}
		}
	}()
	return true
}
