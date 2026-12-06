# changelog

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
