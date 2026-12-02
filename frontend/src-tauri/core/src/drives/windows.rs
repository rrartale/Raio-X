//! Leitura das unidades no Windows: mesmas chamadas do `drives.go`.

use std::mem::{size_of, zeroed};
use std::ptr::{null, null_mut};

use windows_sys::Win32::Foundation::{CloseHandle, INVALID_HANDLE_VALUE, MAX_PATH};
use windows_sys::Win32::Storage::FileSystem::{
    CreateFileW, GetDiskFreeSpaceExW, GetDriveTypeW, GetLogicalDrives, GetVolumeInformationW,
    FILE_SHARE_READ, FILE_SHARE_WRITE, OPEN_EXISTING,
};
use windows_sys::Win32::System::Ioctl::{
    PropertyStandardQuery, StorageDeviceProperty, StorageDeviceSeekPenaltyProperty,
    DEVICE_SEEK_PENALTY_DESCRIPTOR, IOCTL_STORAGE_QUERY_PROPERTY, STORAGE_DEVICE_DESCRIPTOR,
    STORAGE_PROPERTY_QUERY,
};
use windows_sys::Win32::System::IO::DeviceIoControl;

use super::{build_drive, bus_name, Drive, DriveKind, RawDrive, MEDIA_UNKNOWN};

// Valores de GetDriveTypeW.
const DRIVE_REMOVABLE: u32 = 2;
const DRIVE_FIXED: u32 = 3;
const DRIVE_REMOTE: u32 = 4;
const DRIVE_CDROM: u32 = 5;
const DRIVE_RAMDISK: u32 = 6;

fn wide(s: &str) -> Vec<u16> {
    s.encode_utf16().chain(std::iter::once(0)).collect()
}

fn from_wide(buf: &[u16]) -> String {
    let fim = buf.iter().position(|&c| c == 0).unwrap_or(buf.len());
    String::from_utf16_lossy(&buf[..fim])
}

pub fn list() -> Result<Vec<Drive>, String> {
    let mask = unsafe { GetLogicalDrives() };
    if mask == 0 {
        return Err(format!(
            "GetLogicalDrives falhou: {}",
            std::io::Error::last_os_error()
        ));
    }
    let mut out = Vec::new();
    for i in 0..26u32 {
        if mask & (1 << i) == 0 {
            continue;
        }
        let letra = char::from(b'A' + i as u8);
        let root = format!("{letra}:\\");
        let root_w = wide(&root);
        let kind = match unsafe { GetDriveTypeW(root_w.as_ptr()) } {
            DRIVE_FIXED => DriveKind::Fixed,
            DRIVE_REMOVABLE => DriveKind::Removable,
            DRIVE_REMOTE => DriveKind::Remote,
            DRIVE_CDROM => DriveKind::Optical,
            DRIVE_RAMDISK => DriveKind::RamDisk,
            _ => continue, // DRIVE_UNKNOWN ou DRIVE_NO_ROOT_DIR
        };
        let volume = volume_info(&root_w);
        let space = if volume.is_some() {
            free_space(&root_w)
        } else {
            None
        };
        let media = if volume.is_some() && kind.has_media_info() {
            Some(media_type(letra))
        } else {
            None
        };
        out.push(build_drive(RawDrive {
            letter: format!("{letra}:"),
            root,
            kind,
            volume,
            space,
            media,
        }));
    }
    Ok(out)
}

fn volume_info(root_w: &[u16]) -> Option<(String, String)> {
    let mut nome = [0u16; MAX_PATH as usize + 1];
    let mut fs = [0u16; MAX_PATH as usize + 1];
    let (mut serial, mut max_comp, mut flags) = (0u32, 0u32, 0u32);
    let ok = unsafe {
        GetVolumeInformationW(
            root_w.as_ptr(),
            nome.as_mut_ptr(),
            nome.len() as u32,
            &mut serial,
            &mut max_comp,
            &mut flags,
            fs.as_mut_ptr(),
            fs.len() as u32,
        )
    };
    (ok != 0).then(|| (from_wide(&nome), from_wide(&fs)))
}

fn free_space(root_w: &[u16]) -> Option<(u64, u64)> {
    let (mut livre_usuario, mut total, mut livre_total) = (0u64, 0u64, 0u64);
    let ok = unsafe {
        GetDiskFreeSpaceExW(
            root_w.as_ptr(),
            &mut livre_usuario,
            &mut total,
            &mut livre_total,
        )
    };
    (ok != 0).then_some((total, livre_total))
}

/// Consulta `IOCTL_STORAGE_QUERY_PROPERTY` para saber se a unidade tem "seek
/// penalty" (HD) ou não (SSD), e o barramento. Não requer administrador.
fn media_type(letra: char) -> (String, String) {
    let caminho = wide(&format!("\\\\.\\{letra}:"));
    // Acesso 0: só consulta propriedades, não abre o volume para leitura.
    let h = unsafe {
        CreateFileW(
            caminho.as_ptr(),
            0,
            FILE_SHARE_READ | FILE_SHARE_WRITE,
            null(),
            OPEN_EXISTING,
            0,
            null_mut(),
        )
    };
    if h == INVALID_HANDLE_VALUE {
        return (MEDIA_UNKNOWN.into(), String::new());
    }

    let mut bus = String::new();
    let mut q: STORAGE_PROPERTY_QUERY = unsafe { zeroed() };
    q.PropertyId = StorageDeviceProperty;
    q.QueryType = PropertyStandardQuery;
    // O descritor tem dados de tamanho variável depois do cabeçalho; 1 KiB basta
    // para chegar ao BusType, como o buffer de 512 bytes do Go.
    let mut buf = [0u64; 128];
    let mut ret = 0u32;
    let ok = unsafe {
        DeviceIoControl(
            h,
            IOCTL_STORAGE_QUERY_PROPERTY,
            &q as *const _ as *const _,
            size_of::<STORAGE_PROPERTY_QUERY>() as u32,
            buf.as_mut_ptr() as *mut _,
            size_of_val(&buf) as u32,
            &mut ret,
            null_mut(),
        )
    };
    if ok != 0 && ret as usize >= size_of::<STORAGE_DEVICE_DESCRIPTOR>() {
        let desc = unsafe { &*(buf.as_ptr() as *const STORAGE_DEVICE_DESCRIPTOR) };
        bus = bus_name(desc.BusType as u32).to_string();
    }

    q.PropertyId = StorageDeviceSeekPenaltyProperty;
    let mut sp: DEVICE_SEEK_PENALTY_DESCRIPTOR = unsafe { zeroed() };
    let mut ret = 0u32;
    let ok = unsafe {
        DeviceIoControl(
            h,
            IOCTL_STORAGE_QUERY_PROPERTY,
            &q as *const _ as *const _,
            size_of::<STORAGE_PROPERTY_QUERY>() as u32,
            &mut sp as *mut _ as *mut _,
            size_of::<DEVICE_SEEK_PENALTY_DESCRIPTOR>() as u32,
            &mut ret,
            null_mut(),
        )
    };
    unsafe { CloseHandle(h) };
    if ok == 0 || ret < 9 {
        return (MEDIA_UNKNOWN.into(), bus);
    }
    let media = if sp.IncursSeekPenalty != 0 {
        "HD"
    } else {
        "SSD"
    };
    (media.into(), bus)
}
