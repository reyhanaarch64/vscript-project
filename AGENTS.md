# panduan agent untuk proyek geats

dokumen ini adalah panduan kerja untuk agent yang mengubah repository geats. untuk perilaku bahasa/runtime yang lebih rinci, baca `SPEC.md`; untuk pekerjaan yang belum selesai, baca `ROADMAP.md`.

## ringkasan proyek

geats adalah bahasa scripting general-purpose yang diinterpretasikan, ditulis dengan go. source program memakai ekstensi `.gts`. standard library di-import secara eksplisit melalui specifier `std:*`. package manager belum tersedia.

proyek ini tidak lagi memiliki fitur video/audio, renderer, timeline, atau dependency multimedia. jangan menghidupkan kembali fitur-fitur tersebut sebagai bagian dari perubahan geats.

## struktur kode

- `cmd/geats/main.go`: entry point CLI, pembacaan file program, pemetaan argumen CLI ke `std.os.args()`.
- `engine/lexer.go`, `engine/token.go`: tokenisasi source.
- `engine/parser.go`, `engine/ast.go`: grammar dan node AST.
- `engine/runtime.go`, `engine/value.go`, `engine/control.go`: evaluator, environment, nilai runtime, dan kontrol loop.
- `engine/builtin_*.go`: fitur inti global seperti `input()` dan `print()`; `engine/stdlib_*.go`: standard library per tanggung jawab, diregistrasikan di `engine/stdlib_modules.go`.
- `engine/package_resolver.go`: resolver package lokal dari `.geats_modules` dan `manifest.yaml`.
- `engine/*_test.go`: unit/integration tests lexer, parser, runtime, modules/packages, standard library, HTTP, dan proses.
- `examples/`: program `.gts`, termasuk contoh module di `examples/modules/`.
- `.github/workflows/release.yml`: build binary lintas platform dan upload assets saat tag `v*` dipush.
- `README.md`: panduan pemakaian ringkas.
- `SPEC.md`: kontrak bahasa dan standard library yang saat ini diimplementasikan.
- `ROADMAP.md`: status fitur dan rencana teknis, bukan spesifikasi perilaku.
- `build.sh`: build binary tanpa CGO ke `dist/geats`.

## kontrak versioning dan rilis

geats mengikuti SemVer dengan aturan berikut untuk semua rilis:

- patch (`0.0.x`) hanya untuk perbaikan bug, typo, security fix, optimasi kecil, atau pembaruan dokumentasi. rilis patch tidak boleh menambahkan fitur, standard library, atau tool CLI.
- minor (`0.x.0`) untuk fitur baru, standard library baru, tool CLI baru, dan perubahan breaking selama versi masih `0.x.x`. mulai dari versi minor saat ini, naikkan angka minor dan reset patch ke `0`.
- major (`1.0.0`) hanya jika fitur inti sudah stabil, SPEC final, dan proyek siap menjaga kompatibilitas backward. jangan naik ke `1.0.0` hanya karena akumulasi fitur atau permintaan rilis.
- sebelum menyiapkan rilis, bandingkan perubahan terhadap versi rilis terakhir dan pilih bump terkecil yang sesuai aturan di atas. Samakan versi CLI, build script, dokumentasi versi, changelog, tag, dan binary release; jangan membuat tag yang menduplikasi versi yang sudah ada.

## perintah pengembangan

jalankan dari root repository:

```sh
gofmt -w path/to/changed.go
go test ./...
go vet ./...
go test -race ./...
./build.sh
./dist/geats examples/hello.gts
```

gunakan test yang paling sempit untuk iterasi, lalu jalankan checks yang relevan sebelum selesai. untuk perubahan runtime, parser, module, atau standard library, minimal jalankan `go test ./...`; jalankan vet/race/build jika perubahan menyentuh concurrency, proses, HTTP, atau integrasi.

buat test yang deterministik:

- gunakan `t.TempDir()` untuk filesystem dan hindari menulis ke direktori kerja repository.
- gunakan database SQLite sementara atau `:memory:`; uji parameter binding, transaksi, dan cleanup tanpa menyentuh database pengguna.
- uji `input()` dengan pipe/reader yang menutup stdin; pastikan prompt, beberapa baris, EOF, dan baris terakhir tanpa newline.
- gunakan `httptest` atau loopback untuk HTTP; jangan bergantung pada internet publik.
- gunakan helper process yang dibuat dari test binary untuk mengetes `std.os.run`; jangan mengandalkan executable sistem tertentu jika test bisa dibuat portable.
- jangan membuat test server/proses yang dibiarkan hidup setelah test berakhir.

## konvensi implementasi

- ikuti pembagian tanggung jawab yang sudah ada; standard module baru umumnya punya file `engine/stdlib_<nama>.go` dan didaftarkan di `engine/stdlib_modules.go`.
- semua API standard library harus berada di module `std:*`, kecuali fitur inti `input`, `print`, `print.out`, dan `print.err` yang tersedia global. update tes dan dokumentasi untuk setiap API baru.
- pertahankan module lokal serta `ModuleResolver` terpisah dari registry standard library. package manager/registry belum ada; jangan menambahkannya sebagai efek samping perubahan lain.
- package lokal saat ini dibaca dari `<working-directory>/.geats_modules/<name>/manifest.yaml`; dependency Git dan lockfile memakai `modules.yaml`/`modules.lock.yaml`. format/nama konfigurasi TOML lama ditolak.
- gunakan error eksplisit dan validasi input. jangan menyamarkan error menjadi `null`, `false`, atau nilai sukses.
- jangan mengubah grammar atau perilaku semantik tanpa tes yang mengunci perilaku baru dan pembaruan `SPEC.md`.
- jika fitur memang belum dibuat, tandai sebagai belum tersedia di spec/roadmap; jangan dokumentasikan rencana sebagai fitur yang sudah ada.
- pertahankan ekstensi `.gts`, nama binary/CLI `geats`, dan gaya penulisan proyek.
- jangan menambahkan dependency kecuali dibutuhkan. SQLite memakai `modernc.org/sqlite` pure-Go agar build tetap kompatibel dengan `CGO_ENABLED=0`; konfigurasi package memakai `gopkg.in/yaml.v3`.
- perubahan source Go harus diformat dengan `gofmt`. hindari perubahan yang tidak terkait dan jangan menimpa perubahan lokal yang bukan bagian tugas.

## panduan git dan handoff

- cek `git status` dan diff sebelum mengedit; repository atau worktree dapat berisi perubahan lain.
- jangan gunakan operasi git destruktif untuk membersihkan perubahan yang bukan milik tugas.
- untuk setiap perubahan, penambahan fitur, atau modifikasi yang cukup besar, jalankan validasi yang relevan lalu buat commit dan push ke branch kerja aktif, kecuali pengguna meminta sebaliknya atau push terhalang.
- setelah perubahan, laporkan file/fitur yang berubah, checks yang dijalankan, dan hal yang masih belum terselesaikan.
