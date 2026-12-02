//! Lógica do Raio-X do Disco em Rust.
//!
//! Migração gradual do backend Go (`internal/core`). Este crate não depende do
//! Tauri, para poder ser testado sozinho e conferido para Windows a partir de
//! qualquer sistema (`cargo check --target x86_64-pc-windows-msvc`).

pub mod drives;
