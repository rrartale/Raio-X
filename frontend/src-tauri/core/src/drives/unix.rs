//! Leitura das unidades no Linux/macOS. O Raio-X é um app de Windows; isto
//! existe para rodar e testar a interface Tauri fora dele (desenvolvimento e CI).

use std::ffi::CString;
use std::fs;
use std::path::Path;

use super::{build_drive, Drive, DriveKind, RawDrive, MEDIA_UNKNOWN};

const REDE: &[&str] = &["nfs", "nfs4", "cifs", "smb3", "sshfs", "fuse.sshfs"];

pub fn list() -> Result<Vec<Drive>, String> {
    let mounts =
        fs::read_to_string("/proc/mounts").map_err(|e| format!("ler /proc/mounts: {e}"))?;
    let mut out = Vec::new();
    let mut vistos = std::collections::HashSet::new();
    for linha in mounts.lines() {
        let c: Vec<&str> = linha.split_whitespace().collect();
        let [dev, ponto, fs_tipo, ..] = c[..] else {
            continue;
        };
        let ponto = ponto.replace("\\040", " ");
        let rede = REDE.contains(&fs_tipo);
        if !(dev.starts_with("/dev/") || rede) || !vistos.insert(ponto.clone()) {
            continue;
        }
        let nome_dev = dev.rsplit('/').next().unwrap_or(dev);
        let removivel = ler_sys(nome_dev, "removable").as_deref() == Some("1");
        let kind = if rede {
            DriveKind::Remote
        } else if removivel {
            DriveKind::Removable
        } else {
            DriveKind::Fixed
        };
        let rotulo = Path::new(&ponto)
            .file_name()
            .map(|n| n.to_string_lossy().into_owned())
            .unwrap_or_else(|| "Sistema".into());
        let media = ler_sys(nome_dev, "queue/rotational").map(|r| {
            let m = match r.as_str() {
                "1" => "HD",
                "0" => "SSD",
                _ => MEDIA_UNKNOWN,
            };
            (m.to_string(), String::new())
        });
        out.push(build_drive(RawDrive {
            letter: ponto.clone(),
            root: ponto.clone(),
            kind,
            volume: Some((rotulo, fs_tipo.to_string())),
            space: espaco(&ponto),
            media,
        }));
    }
    Ok(out)
}

/// Lê /sys/class/block/<dev>/<arquivo> (para partições, sobe até o disco).
fn ler_sys(dev: &str, arquivo: &str) -> Option<String> {
    let base = Path::new("/sys/class/block").join(dev);
    let tentar = |p: &Path| {
        fs::read_to_string(p.join(arquivo))
            .ok()
            .map(|s| s.trim().to_string())
    };
    tentar(&base).or_else(|| {
        let real = fs::canonicalize(&base).ok()?;
        tentar(real.parent()?)
    })
}

fn espaco(ponto: &str) -> Option<(u64, u64)> {
    let c = CString::new(ponto).ok()?;
    let mut st: libc::statvfs = unsafe { std::mem::zeroed() };
    if unsafe { libc::statvfs(c.as_ptr(), &mut st) } != 0 {
        return None;
    }
    // f_bfree (todo o espaço livre, incluindo o reservado) equivale ao
    // "TotalNumberOfFreeBytes" que o Windows devolve e o Go usa.
    let fr = st.f_frsize as u64;
    Some((st.f_blocks as u64 * fr, st.f_bfree as u64 * fr))
}
