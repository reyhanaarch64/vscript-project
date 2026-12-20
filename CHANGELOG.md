# changelog

## 0.13.0

- menambahkan API table CSV/YAML yang mempertahankan urutan header dan mendukung konversi kolom angka secara eksplisit; API lama tetap kompatibel

## 0.12.0

- menambahkan `geats start` untuk menjalankan entry project yang didefinisikan di `geats.yaml`

## 0.11.0

- menambahkan `std.path.basename(path)` untuk mengambil nama file/directory terakhir dari path

## 0.10.0

- menghapus opsi CLI `geats -u`/`--update`; pasang atau perbarui binary dengan menjalankan ulang installer resmi dari website

## 0.9.0

- menambahkan `geats -u`/`--update` untuk mengecek GitHub Releases dan meng-update binary setelah konfirmasi

## 0.8.0

- menambahkan builtin global `typeOf(value)` untuk memeriksa tipe nilai Geats

## aturan versioning

- mulai sekarang, patch `0.0.x` hanya untuk bug fix, typo, security fix, optimasi kecil, atau update dokumentasi; tidak boleh ada fitur baru.
- minor `0.x.0` untuk fitur, standard library, dan tool CLI baru, serta perubahan breaking selama masih di `0.x.x`.
- `1.0.0` hanya saat fitur inti stabil, SPEC final, dan proyek siap menjaga kompatibilitas backward.

## 0.7.0

- menambahkan komentar blok `/* ... */` dan mempertahankannya saat formatting
- menambahkan module `std:mcp` untuk parse/encode JSON-RPC 2.0, membangun pesan dan input schema MCP, serta I/O stdio

## 0.6.0

- menambahkan log request bergaya Python ke `geats serve`
- menambahkan `--debug-mode` untuk melaporkan error JavaScript, console, dan request fetch/XHR ke terminal

## 0.5.0

- menambahkan command `geats serve` untuk meng-host file statis dengan directory listing
- menambahkan opsi `--directory`/`-d`, `--bind`/`-b`, dan `--port`/`-p`

## 0.4.0

- menambahkan standard module URL, XML, CSV, YAML, dan ZIP
- membatasi ukuran parse/encode data dan ekstraksi ZIP; ekstraksi menolak traversal dan symlink

## 0.3.0

- menambahkan standard module `std:uuid`, `std:regex`, dan `std:base64`
- menambahkan evaluasi kode inline melalui `geats -e`
- menambahkan syntax check file/pola dengan `geats --check`/`-c` dan opsi recursive `-r`
- memigrasikan konfigurasi package sepenuhnya ke YAML: `modules.yaml`, `modules.lock.yaml`, dan `manifest.yaml`; nama/format TOML lama ditolak

## 0.2.0

- menambahkan template string backtick dengan interpolasi expression `${...}`
- menambahkan operator compound assignment `+=` dan `-=`
- memperbarui formatter, linter, dan versi CLI ke 0.2.0

## 0.1.0

- memperkenalkan geats sebagai bahasa scripting general-purpose
- menggunakan ekstensi source `.gts`
- menghapus renderer, audio/video, font, timeline, dan dependency multimedia
- menambahkan module lokal dengan named import/export, cache per eksekusi, dan deteksi cyclic import
- memisahkan resolusi module melalui `ModuleResolver` agar strategi package dapat ditambahkan kemudian
- mewajibkan import eksplisit untuk standard library melalui namespace `std`
- menambahkan standard HTTP client/server dan memisahkan standard library per tanggung jawab
- menambahkan `std:os` untuk eksekusi proses tanpa shell dan informasi proses/platform
- menambahkan `std:sqlite` untuk database SQLite, parameter binding, query, dan transaksi
- menjadikan `input()` builtin inti untuk membaca stdin dengan EOF sebagai `null`
- menjadikan `print()`, `print.out()`, dan `print.err()` builtin inti tanpa import `std:io`
- menambahkan mutasi langsung array/object, termasuk nested collection dan assignment melalui alias/function
- menambahkan resolver package lokal dari `.geats_modules` dengan manifest TOML; download package belum tersedia
- menambahkan diagnostik CLI satu baris berbahasa inggris dengan kode error dan lokasi source
- menampilkan error berwarna merah di terminal interaktif; `geats --help` tersedia dalam bahasa inggris
- menambahkan `try`/`catch`/`throw` serta `finally` opsional untuk error runtime/library synchronous
- menambahkan stack trace function per execution context, diagnostik HTTP callback asynchronous dengan kode/lokasi, dan pelaporan cleanup error tanpa menghilangkan error utama
- menyelesaikan kontrak semantik scope, assignment, dan range; menolak batas range/parameter HTTP non-finite atau di luar rentang integer runtime
- menambahkan builtin collection `push`, `pop`, `contains`, `join`, `slice`, `keys`, `values`, dan `hasKey`
- menambahkan iterasi array/object dengan snapshot deterministik dan `std.json.decode`
- menambahkan string utilities Unicode di `std:string`, lambda dengan closure, trailing default parameter, dan `return` tanpa expression
- membangun CLI tanpa CGO atau library native
- menambahkan dependency Git HTTPS/SSH melalui `module.yaml`, download transitif saat import, cache, serta lock commit dan SHA-256 di `module.lock.yaml`
- menyelesaikan tahap 6: `exit(code)`, semantik filesystem/path, dan batas/config/header HTTP
- menambahkan REPL, formatter, test runner, execution trace, dan linter CLI
- menambahkan `std:mail` untuk mengirim email SMTP dengan TLS, body text/HTML, dan attachment
