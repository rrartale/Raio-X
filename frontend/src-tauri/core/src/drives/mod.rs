//! Unidades (tela "Unidades"). Equivale a `internal/core/drives.go`.

use serde::Serialize;

#[cfg(unix)]
mod unix;
#[cfg(windows)]
mod windows;

/// Texto usado quando o sistema não informa se a unidade é HD ou SSD.
pub const MEDIA_UNKNOWN: &str = "Tipo não identificado";

/// Descreve uma unidade detectada. Os nomes dos campos no JSON são os mesmos do
/// `core.Drive` em Go, para a interface não mudar.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Drive {
    pub letter: String,
    pub root: String,
    pub label: String,
    #[serde(rename = "fileSystem")]
    pub file_system: String,
    /// Disco local, Unidade removível, Unidade de rede...
    pub kind: String,
    /// HD, SSD ou "Tipo não identificado".
    pub media: String,
    pub bus: String,
    pub total: u64,
    pub free: u64,
    pub used: u64,
    pub ready: bool,
    pub ready_note: String,
}

/// Tipo da unidade, como o `GetDriveTypeW` do Windows informa.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum DriveKind {
    Fixed,
    Removable,
    Remote,
    Optical,
    RamDisk,
}

impl DriveKind {
    pub fn label(self) -> &'static str {
        match self {
            DriveKind::Fixed => "Disco local",
            DriveKind::Removable => "Unidade removível",
            DriveKind::Remote => "Unidade de rede",
            DriveKind::Optical => "Unidade óptica",
            DriveKind::RamDisk => "Disco de RAM",
        }
    }

    /// Só discos locais e removíveis respondem à consulta de HD/SSD.
    pub fn has_media_info(self) -> bool {
        matches!(self, DriveKind::Fixed | DriveKind::Removable)
    }
}

/// Volume lido do sistema; `None` em `volume` ou `space` significa que a leitura falhou.
pub struct RawDrive {
    pub letter: String,
    pub root: String,
    pub kind: DriveKind,
    /// (rótulo, sistema de arquivos)
    pub volume: Option<(String, String)>,
    /// (capacidade total, espaço livre)
    pub space: Option<(u64, u64)>,
    /// (HD/SSD/desconhecido, barramento)
    pub media: Option<(String, String)>,
}

/// Monta o `Drive` a partir do que foi lido, com as mesmas regras do Go.
pub fn build_drive(raw: RawDrive) -> Drive {
    let mut d = Drive {
        letter: raw.letter,
        root: raw.root,
        label: String::new(),
        file_system: String::new(),
        kind: raw.kind.label().to_string(),
        media: MEDIA_UNKNOWN.to_string(),
        bus: String::new(),
        total: 0,
        free: 0,
        used: 0,
        ready: false,
        ready_note: String::new(),
    };
    let Some((label, fs)) = raw.volume else {
        d.ready_note = "Unidade sem mídia ou indisponível".into();
        return d;
    };
    d.label = if label.is_empty() {
        d.kind.clone()
    } else {
        label
    };
    d.file_system = fs;
    match raw.space {
        Some((total, free)) => {
            d.total = total;
            d.free = free.min(total);
            d.used = total - d.free;
            d.ready = true;
        }
        None => d.ready_note = "Não foi possível ler a capacidade".into(),
    }
    if raw.kind.has_media_info() {
        if let Some((media, bus)) = raw.media {
            d.media = media;
            d.bus = bus;
        }
    }
    d
}

/// Nome do barramento (`STORAGE_BUS_TYPE` do Windows).
pub fn bus_name(bus_type: u32) -> &'static str {
    match bus_type {
        1 => "SCSI",
        3 => "ATA",
        7 => "USB",
        8 => "RAID",
        10 => "SAS",
        11 => "SATA",
        12 => "SD",
        13 => "MMC",
        15 => "Virtual",
        17 => "NVMe",
        _ => "",
    }
}

/// Lista as unidades do computador.
pub fn list_drives() -> Result<Vec<Drive>, String> {
    #[cfg(windows)]
    {
        windows::list()
    }
    #[cfg(unix)]
    {
        unix::list()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn raw(kind: DriveKind) -> RawDrive {
        RawDrive {
            letter: "C:".into(),
            root: "C:\\".into(),
            kind,
            volume: Some(("Windows".into(), "NTFS".into())),
            space: Some((1000, 250)),
            media: Some(("SSD".into(), "NVMe".into())),
        }
    }

    #[test]
    fn disco_local_completo() {
        let d = build_drive(raw(DriveKind::Fixed));
        assert_eq!(d.kind, "Disco local");
        assert_eq!((d.total, d.free, d.used), (1000, 250, 750));
        assert!(d.ready);
        assert_eq!((d.media.as_str(), d.bus.as_str()), ("SSD", "NVMe"));
    }

    #[test]
    fn sem_midia() {
        let mut r = raw(DriveKind::Optical);
        r.volume = None;
        let d = build_drive(r);
        assert!(!d.ready);
        assert_eq!(d.ready_note, "Unidade sem mídia ou indisponível");
        assert_eq!(d.label, "");
        assert_eq!(d.media, MEDIA_UNKNOWN);
    }

    #[test]
    fn capacidade_ilegivel() {
        let mut r = raw(DriveKind::Fixed);
        r.space = None;
        let d = build_drive(r);
        assert!(!d.ready);
        assert_eq!(d.ready_note, "Não foi possível ler a capacidade");
        assert_eq!(d.file_system, "NTFS");
    }

    #[test]
    fn rotulo_vazio_usa_o_tipo() {
        let mut r = raw(DriveKind::Removable);
        r.volume = Some((String::new(), "exFAT".into()));
        assert_eq!(build_drive(r).label, "Unidade removível");
    }

    #[test]
    fn rede_nao_mostra_hd_ou_ssd() {
        let d = build_drive(raw(DriveKind::Remote));
        assert_eq!(d.media, MEDIA_UNKNOWN);
        assert_eq!(d.bus, "");
    }

    #[test]
    fn livre_maior_que_total_nao_estoura() {
        let mut r = raw(DriveKind::Fixed);
        r.space = Some((100, 150));
        let d = build_drive(r);
        assert_eq!((d.free, d.used), (100, 0));
    }

    #[test]
    fn barramentos() {
        assert_eq!(bus_name(17), "NVMe");
        assert_eq!(bus_name(11), "SATA");
        assert_eq!(bus_name(7), "USB");
        assert_eq!(bus_name(99), "");
    }

    #[test]
    fn json_igual_ao_do_go() {
        let v = serde_json::to_value(build_drive(raw(DriveKind::Fixed))).unwrap();
        let mut chaves: Vec<&str> = v.as_object().unwrap().keys().map(String::as_str).collect();
        chaves.sort_unstable();
        let mut esperado = [
            "bus",
            "fileSystem",
            "free",
            "kind",
            "label",
            "letter",
            "media",
            "ready",
            "readyNote",
            "root",
            "total",
            "used",
        ];
        esperado.sort_unstable();
        assert_eq!(chaves, esperado);
    }

    #[test]
    fn lista_o_sistema_atual() {
        let ds = list_drives().expect("listar unidades");
        assert!(!ds.is_empty(), "deveria achar ao menos uma unidade");
        for d in ds.iter().filter(|d| d.ready) {
            assert_eq!(d.used + d.free, d.total);
        }
    }
}
