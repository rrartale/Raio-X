//! Janela Tauri do Raio-X do Disco.
//!
//! Migração do Wails/Go para Tauri/Rust, tela por tela. Os comandos aqui têm os
//! mesmos nomes de método do `app.go` (em snake_case) e devolvem o mesmo JSON,
//! para a interface React funcionar sem mudanças. Por enquanto só a tela
//! "Unidades" está ligada ao Rust; as outras usam os dados simulados.

use std::path::Path;

use raiox_core::drives::{self, Drive};

/// Equivale a `App.GetDrives`. Roda fora da thread da interface, porque uma
/// unidade de rede que não responde pode demorar.
#[tauri::command]
async fn get_drives() -> Result<Vec<Drive>, String> {
    tauri::async_runtime::spawn_blocking(drives::list_drives)
        .await
        .map_err(|e| e.to_string())?
}

/// Equivale a `App.OpenFolder`: abre uma pasta existente no gerenciador de arquivos.
#[tauri::command]
fn open_folder(path: String) -> Result<(), String> {
    if !Path::new(&path).is_dir() {
        return Err(format!("A pasta não existe: {path}"));
    }
    #[cfg(windows)]
    let programa = "explorer.exe";
    #[cfg(target_os = "macos")]
    let programa = "open";
    #[cfg(all(unix, not(target_os = "macos")))]
    let programa = "xdg-open";
    std::process::Command::new(programa)
        .arg(&path)
        .spawn()
        .map(|_| ())
        .map_err(|e| format!("Não foi possível abrir {path}: {e}"))
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .invoke_handler(tauri::generate_handler![get_drives, open_folder])
        .run(tauri::generate_context!())
        .expect("erro ao iniciar o Raio-X do Disco");
}
