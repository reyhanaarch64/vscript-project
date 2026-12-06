# roadmap teknis geats

dokumen ini mencatat kondisi bahasa geats saat ini dan rencana pengembangan yang bisa dipakai sebagai acuan implementasi. prioritas disusun berdasarkan kebutuhan umum bahasa scripting, ketergantungan antarfitur, dan risiko perubahan perilaku.

geats adalah bahasa scripting general-purpose yang diinterpretasikan. implementasi saat ini menggunakan lexer, recursive-descent parser, AST, dan evaluator/runtime di Go. target roadmap ini adalah bahasa yang konsisten, mudah dipakai untuk automation dan pemrosesan data, serta tetap ringan tanpa dependency multimedia.

## ringkasan status

penanda untuk checklist: `[x]` selesai, `[~]` sebagian, `[ ]` belum dikerjakan.

| tahap | status | ringkasan |
|---|---|---|
| 0. kontrak semantik | selesai | scope, assignment variable, range fractional, diagnostik, dan batas konversi angka sudah ditetapkan, didokumentasikan, dan dites. |
| 1. collection | selesai | mutasi, helper array, dan utility object tersedia dengan perilaku alias/order yang terdokumentasi. |
| 2. iterasi dan library data | selesai | iterasi array/object deterministik dan `std.json.decode` tersedia dan dites. |
| 3. string dan fungsi | selesai | string utilities Unicode, function expression/closure, default parameter, dan return kosong tersedia dan dites. |
| 4. error handling | selesai | `try`/`catch`/`throw`, `finally`, stack trace function, diagnostik callback HTTP async, dan cleanup error sudah dicakup test; async callback tetap tidak bisa ditangkap oleh script. |
| 5. module dan package | selesai | module lokal, package lokal, deklarasi dependency Git di `module.yaml`, resolver dependency transitif, cache, dan `module.lock.yaml` tersedia. |
| 6. standard library dan CLI | selesai | exit status, semantik filesystem/path, HTTP client limits/header values, serta tes subprocess CLI tersedia. |
| 7. tooling | selesai | REPL persistent, formatter idempotent, test runner dengan assertion, execution trace, dan static linter tersedia. |
| 8. tipe data wajib dan fitur lanjutan | perencanaan | kebutuhan tipe data wajib sudah dicatat, tetapi desain final dan implementasi belum ada. |

## prinsip pengembangan

- tetapkan perilaku bahasa sebelum menambahkan sintaks baru; tulis contoh dan tes semantik terlebih dahulu.
- utamakan error yang jelas daripada konversi tipe atau fallback diam-diam.
- pertahankan sintaks yang sudah dipakai, kecuali perubahan breaking disepakati dan didokumentasikan.
- fitur library harus bisa diuji dengan unit test tanpa mengakses jaringan publik atau filesystem di luar direktori sementara.
- pisahkan fitur inti bahasa, standard library, CLI, dan tooling agar perubahan di satu bagian tidak memaksa perubahan di bagian lain.
- jangan menambahkan class, concurrency, atau type system penuh sebelum fondasi scope, collection, module, dan error selesai.

## kondisi saat ini

### tersedia

- tipe nilai: number (`float64` di runtime), string, boolean, `null`, array, dan object.
- array menyediakan `push`, `pop`, `contains`, `join`, dan `slice`; object menyediakan `keys`, `values`, dan `hasKey`.
- deklarasi variable memakai `let`, assignment variable, dan function declaration bernama.
- function mendukung parameter positional, trailing default parameter, closure, recursion, function expression, dan `return`.
- `if`/`else if`/`else`, `for` dengan range integer inklusif atau iterasi array/object, `while`, `break`, dan `continue`.
- operator unary `!`, `+`, `-`; aritmatika `+`, `-`, `*`, `/`, `%`; equality; perbandingan; dan boolean `&&`/`||`.
- short-circuit untuk `&&`/`||`; hasil operator tersebut boolean.
- akses array/string dengan index, akses object dengan key, dan property `length` untuk string, array, dan object.
- standard library di-import secara eksplisit melalui `std:*`: `std:math`, `std:fs`, `std:path`, `std:json`, `std:string`, `std:env`, `std:time`, `std:os`, `std:sqlite`, `std:HttpReq`, dan `std:httpServer`; `std:http` menggabungkan API HTTP.
- input/output dasar adalah fitur inti tanpa import: `input(prompt?)` membaca stdin; `print(...)` dan `print.out(...)` menulis ke stdout; `print.err(...)` menulis ke stderr.
- filesystem, path, JSON encode/decode, string utilities, environment variable, dan waktu tersedia melalui `std.fs`, `std.path`, `std.json`, `std.string`, `std.env`, dan `std.time`.
- HTTP client `std.HttpReq(method, url, body?, headers?)` menghasilkan object `status`, `body`, `ok`, dan `headers`.
- HTTP server lokal tersedia melalui `std.HttpServer(port, handler, host?)`; default bind ke `127.0.0.1`, ukuran request body dibatasi 1 MiB, dan shutdown mendukung `SIGINT`/`SIGTERM`.
- `std.os` menyediakan eksekusi executable tanpa shell, cwd, argumen script, platform, dan arsitektur.
- `std.sqlite` menyediakan database SQLite, parameter binding, query row ke object, dan transaksi.
- `exit(code)` mengembalikan status 0–255 setelah blok `finally` dan cleanup resource runtime selesai.
- path relatif filesystem dihitung dari working directory proses; `std.fs.exists`/`isFile`/`isDir` hanya mengembalikan false untuk path yang tidak ada dan meneruskan error lain.
- HTTP client punya timeout/batas response yang dapat dikonfigurasi dan mempertahankan seluruh nilai header.
- package lokal di `.geats_modules/<nama>/` dapat di-import lewat nama package; `manifest.toml` menentukan entry `.gts`.
- module lokal/package mendukung named import/export, cache per eksekusi, deteksi siklus, dan custom `ModuleResolver`.
- CLI dapat menjalankan file `.gts` dan menampilkan versi.

### batasan semantik yang diketahui

- deklarasi `let` di dalam `if`, loop, atau block biasa memakai environment yang sama dengan scope luar. tidak ada block scope terpisah.
- assignment ke nama yang belum ada membuat variable baru di environment saat ini, bukan menghasilkan undefined-variable error.
- array dan object mendukung assignment langsung ke elemen/index/property, termasuk nested mutation.
- iterasi collection mengevaluasi iterable sekali dan memakai snapshot dangkal; iterasi object memproses key dalam urutan alfabetis.
- batas `for` fractional dipotong menuju nol; perilaku ini didokumentasikan dan dipertahankan sebagai kontrak semantik.
- variadic parameter belum tersedia; default parameter harus berurutan di akhir signature.
- belum ada string interpolation.
- tidak ada `break`/`continue` berlabel untuk keluar dari beberapa loop sekaligus.
- debugger interaktif dengan breakpoint dan evaluasi variable belum tersedia; gunakan `geats trace` untuk melihat statement yang dieksekusi.
- error lexical/syntax terjadi sebelum runtime; runtime/library synchronous dapat ditangkap. error top-level yang tidak ditangani menghentikan program. callback HTTP asynchronous tidak bisa ditangkap oleh script.
- runtime menggunakan `nil` Go untuk merepresentasikan `null`; belum ada tipe nilai khusus atau type checking statis.
- tidak ada string interpolation, variadic parameter, atau method syntax untuk string/array/object.

## rencana prioritas

### tahap 0: kontrak semantik dan fondasi runtime

**tujuan:** kurangi perilaku implisit yang mengejutkan sebelum menambah sintaks/library yang lebih besar.

**pekerjaan:**

- [x] scope aktual didokumentasikan dan dites; `let` di block berbagi environment, sementara function tetap memiliki environment lokal.
- [x] assignment ke nama tak dikenal membuat variable di environment saat ini; assignment dalam function tidak bocor ke environment luar.
- [x] batas fractional range dipotong menuju nol; perilaku didokumentasikan dan dites.
- [x] aturan truthiness, perbandingan campuran tipe, `+` pada string, dan equality object/array sudah didokumentasikan di `SPEC.md`.
- [x] error lexer/parser/runtime/library dan callback HTTP async menyertakan lokasi serta kode jika tersedia; error cleanup tidak menghilangkan error utama.
- [x] validasi `NaN`, `Inf`, dan nilai di luar rentang sebelum konversi angka ke integer, termasuk range loop dan parameter HTTP.
- [x] format CLI menggunakan kode error dan satu baris pesan; teks pesan tetap bukan API publik.

**kriteria selesai:**

- [x] ada bagian spesifikasi semantik di dokumen bahasa (`SPEC.md`).
- [x] ada tes untuk shadowing, assignment variable luar, variable tak dikenal, nested block/loop, tipe operand, dan batas range.
- [x] perilaku error konsisten dan tidak membuat panic yang tidak terkontrol.

### tahap 1: collection yang praktis

**tujuan:** memungkinkan program memproses data tanpa workaround melalui function atau JSON string.

**pekerjaan:**

- [x] tambahkan assignment array dan object: `items[index] = value` dan `user.name = value`.
- [x] dukung nested assignment seperti `data.user.tags[0] = "go"` dengan validasi target assignment.
- [x] tambahkan built-in array `push`, `pop`, `contains`, `join`, dan `slice` dengan kontrak mutasi dan return value yang terdokumentasi.
- [x] tambahkan utilities object `keys`, `values`, dan `hasKey`.
- [x] tetapkan aturan mutation: index array harus integer non-negatif dan menunjuk elemen yang sudah ada; index invalid menghasilkan error. object dapat menambah atau mengganti key. index invalid saat membaca tetap menghasilkan `null`.
- [x] pertahankan urutan array; `keys` dan `values` menghasilkan urutan alfabetis key yang deterministik.

**rekomendasi API awal:**

```geats
let values = [1, 2];
push(values, 3);
values[0] = 10;

let person = { name: "rei" };
person.name = "hana";
```

**kriteria selesai:**

- [x] parser membedakan assignment variable dan assignment target index/property.
- [x] tes mencakup nested collection, index invalid, property tak ada, aliasing dua variable ke array yang sama, mutasi dari function, dan target assignment invalid.
- [x] tes mencakup mutasi lewat alias/function, array kosong, kesetaraan nested, boundary `slice`, dan validasi argumen.
- [x] dokumentasi menjelaskan perilaku mutasi, aliasing, dan urutan hasil object utility.

### tahap 2: iterasi collection dan library data — selesai

**tujuan:** membuat loop dan konversi data umum terasa natural.

**pekerjaan:**

- [x] tambahkan `for item in items` dan `for index, item in items` untuk array; index dimulai dari 0.
- [x] tambahkan `for key, value in object` dengan urutan key alfabetis; object mewajibkan dua variable loop.
- [x] tetapkan iterasi sebagai snapshot dangkal yang dibuat setelah ekspresi iterable dievaluasi sekali.
- [x] tambahkan `std.json.decode(text)` untuk nested array/object/number/string/boolean/null.
- [x] pastikan angka hasil JSON menjadi number runtime dan error syntax menyertakan byte offset jika tersedia.
- konversi umum (`string`, `number`, `typeOf`) ditunda sampai kebijakan konversi disepakati; tidak diperlukan untuk kriteria selesai tahap ini.

**kriteria selesai:**

- [x] tes untuk collection kosong, satu elemen, nested, loop break/continue, snapshot, dan variable loop.
- [x] JSON decode dites untuk seluruh tipe JSON, unicode, nested structure, dan input invalid.
- [x] hasil `std.json.decode(std.json.encode(value))` setara secara struktural dengan `value` untuk tipe yang didukung.

### tahap 3: string dan fungsi

**status: selesai.**

**tujuan:** mendukung text processing dan abstraksi function yang umum tanpa memaksa syntax besar.

**pekerjaan:**

- [x] tambahkan `std.string.contains`, `startsWith`, `endsWith`, `split`, `trim`, `replace`, `lower`, `upper`, dan `substring`.
- [x] konsistenkan index string/substring berdasarkan Unicode code point; grapheme cluster dapat dihitung sebagai beberapa code point.
- string interpolation ditunda karena memerlukan desain syntax dan evaluasi expression tersendiri.
- [x] tambahkan anonymous function/lambda dengan capture environment saat function dibuat.
- [x] tambahkan trailing default parameter yang dievaluasi saat pemanggilan, dengan akses ke parameter sebelumnya dan closure.
- [x] dukung `return` tanpa expression sebagai `return null`.
- variadic parameter ditunda; tidak termasuk kontrak tahap 3.

**kriteria selesai:**

- [x] tes mencakup unicode multi-byte/code point, string kosong, boundary index, escape, closure, lambda, default, recursion, dan jumlah argumen.
- [x] helper string tidak mengubah perilaku konkatenasi `+` yang sudah ada.

### tahap 4: error handling dan diagnostik

**tujuan:** memungkinkan script memulihkan diri dari kegagalan yang bisa diperkirakan.

**pekerjaan:**

- [x] bedakan kategori diagnostik lexical, syntax, runtime, module/import, library, dan internal dengan kode error CLI.
- [x] error tak tertangani menghasilkan exit status non-zero; error synchronous menampilkan lokasi source jika tersedia.
- [x] dukung `try`/`catch (error)`/`throw expression` dan `finally` opsional, termasuk cleanup pada `return`, `break`, `continue`, dan error.
- [x] bedakan nilai yang dilempar program dari error runtime/library; error runtime/library ditangkap sebagai object bertipe dengan kode dan lokasi, sementara nilai custom diteruskan apa adanya.
- [x] error callback HTTP asynchronous mempertahankan kode, lokasi source, dan stack trace; kegagalan handler menghasilkan HTTP 500 dan diagnostik stderr.
- [x] error cleanup tidak menimpa error utama; kegagalan cleanup dilaporkan terpisah.
- [x] error hanya ditangkap oleh blok `catch` eksplisit; nilai error tidak diubah menjadi `null`.
- [x] sertakan stack trace function sederhana per execution context tanpa state global yang mencampur request concurrent.

**kriteria selesai:**

- [x] tes mencakup nested try/catch, rethrow, runtime/library error, throw tak tertangani, stack trace, `finally` pada control flow, dan error handler HTTP asynchronous.
- [x] tes memastikan cleanup SQLite dan server HTTP berjalan saat error tak tertangani; error cleanup tidak menggantikan error utama.

### tahap 5: module dan project layout — selesai

**tujuan:** memungkinkan source code dibagi ke file dan dipakai ulang.

**pekerjaan:**

- [x] named import statis: `import { add, name as alias } from "./math.gts"`.
- [x] named export declaration: `export let` dan `export function`; nama lain private.
- [x] resolve relative path dari file importer, tambah ekstensi `.gts` jika tidak ditulis, dan normalisasi identitas file melalui symlink.
- [x] cache module berdasarkan stable module ID untuk satu kali eksekusi program.
- [x] deteksi cyclic import dan laporkan chain module.
- [x] sediakan `ModuleResolver`/`ModuleSource` abstraction dan `RunWithResolver` agar package resolver kelak dapat ditambahkan tanpa mengubah parser/runtime.
- [x] resolver package lokal membaca `.geats_modules/<nama>/manifest.toml`, memvalidasi entry `.gts`, dan menjalankan export melalui syntax import module yang sama.
- [x] deklarasikan dependency Git langsung di `module.yaml`; tidak perlu command package manager.
- [x] unduh dependency HTTPS/SSH saat import, termasuk dependency transitif dari `module.yaml` package.
- [x] kunci commit dan SHA-256 package tree ke `module.lock.yaml`, validasi cache, dan tolak konflik package bernama sama.
- [x] dukung package di subdirectory monorepo; tolak Git submodule dan symlink di package.
- registry package khusus dan pencarian/solusi versi belum tersedia; gunakan repository Git dan ref eksplisit.

**batas implementasi saat ini:**

- `FileModuleResolver` menerima path relatif (`./`, `../`) atau absolut dengan ekstensi `.gts` opsional.
- named import module lokal harus menyebut nama export secara eksplisit; namespace import lokal tersedia, sedangkan default import, wildcard, re-export, dan side-effect-only import belum tersedia.
- namespace `std` hanya untuk menggabungkan standard module native; seluruh standard library harus di-import dari `std:*`.
- import dievaluasi pada posisi statement dalam urutan source, bukan hoisted.
- setiap import mengikat nilai export ke nama lokal. function export mempertahankan closure module; re-assignment variable scalar yang diekspor setelah binding tidak membuat live binding.
- setiap `Run` membuat cache baru; module tidak di-cache lintas proses atau lintas eksekusi.
- package specifier bare yang tidak terdaftar di `module.yaml` dan tidak ditemukan di `.geats_modules` hanya dapat di-resolve oleh resolver custom.
- dependency Git yang dideklarasikan di `module.yaml` diunduh saat di-import; commit dan hash kontennya dicatat di `module.lock.yaml`.
- package lokal tetap dapat disimpan di `<working-directory>/.geats_modules/<nama>/manifest.toml`.
- manifest package saat ini memerlukan `name` yang sama dengan specifier dan `entry` yang menunjuk file `.gts` di dalam folder package. `version` dan `description` hanya metadata dan tidak dipakai untuk dependency resolution.
- registry eksternal dan pencarian/solusi versi belum tersedia; ref Git ditentukan eksplisit dalam `module.yaml`.

**kriteria selesai:**

- [x] tes import relatif/nested, alias, privacy export, cache import berulang, resolver custom, missing export/file, dan cyclic import.
- [x] nested import di-resolve relatif terhadap module yang meng-import.
- [x] contoh module tersedia di `examples/modules`.
- [x] program dapat memakai custom resolver tanpa perubahan parser maupun evaluator.
- [x] package lokal dengan manifest TOML, named/namespace import, nested relative import, cache, dan validasi path.

### tahap 6: standard library sistem dan CLI

**tujuan:** memperkuat geats untuk automation dan pemakaian command-line.

**sudah tersedia:**

- [x] standard library dipisah berdasarkan tanggung jawab dan di-import secara eksplisit memakai prefix `std:*`; input/output dasar tetap menjadi fitur inti.
- [x] modul `std:math`, `std:fs`, `std:path`, `std:json`, `std:env`, `std:time`, `std:os`, `std:sqlite`, `std:HttpReq`, `std:httpServer`, serta gabungan `std:http`.
- [x] output stdout/stderr melalui `print`, `print.out`, dan `print.err` tanpa import.
- [x] `input(prompt?)` untuk membaca stdin, prompt opsional, baris terakhir tanpa newline, dan EOF sebagai `null`.
- [x] HTTP server `std.HttpServer(port, handler, host?)`, response string/object, bind loopback default, batas body 1 MiB, dan graceful shutdown.
- [x] test untuk input/EOF, SQLite query/parameter binding/transaksi/cleanup, standard module, dan HTTP server-client round-trip.
- [x] `std.os` untuk menjalankan executable tanpa shell, mengakses cwd/args/platform/arch, dan mengembalikan stdout/stderr/exit code.
- [x] `std.sqlite` dengan open/exec/query/close, parameter binding, transaksi, dan cleanup runtime.

**pekerjaan:**

- [x] argumen program tersedia melalui `std.os.args()` dan filename source melalui `__file`.
- [x] `geats --help` dan `geats -h` menampilkan panduan bahasa inggris; diagnostic CLI memakai kode error dan warna merah di terminal interaktif.
- [x] implementasikan `exit(code)` dengan validasi status, eksekusi `finally`, cleanup resource, dan propagation status CLI.
- [x] kembalikan error filesystem selain `os.ErrNotExist` dari `exists`, `isFile`, dan `isDir`.
- [x] tetapkan dan dokumentasikan path relatif terhadap working directory proses saat operasi dilakukan.
- [x] tambahkan timeout dan batas ukuran response HTTP yang dapat dikonfigurasi serta akses ke seluruh nilai header.

**kriteria selesai:**

- [x] CLI dites dengan temporary source files dan subprocess end-to-end untuk help, exit status, diagnostik, stdout/stderr, argumen, stdin, dan file path.
- [x] perilaku exit code, stdout/stderr, argumen, stdin, dan file path tercakup.

### tahap 7: tooling pengembangan

**tujuan:** membuat program geats lebih mudah dikembangkan dan diuji.

**pekerjaan:**

- [x] tampilkan error CLI satu baris dalam bahasa inggris dengan kode dan lokasi filename/baris/kolom untuk error syntax, runtime, import, serta pemanggilan library synchronous.
- [x] sediakan `geats --help` dan `geats -h` dengan panduan bahasa inggris.
- [x] gunakan warna merah untuk error di terminal interaktif, tanpa escape code pada output non-terminal atau saat `NO_COLOR` diatur.
- [x] REPL dengan state session, multi-line input, dan error yang tidak mematikan sesi.
- [x] formatter memakai parser/AST, idempotent, serta mempertahankan line comment.
- [x] test runner dengan builtin `assert`, isolasi per file, dan laporan pass/fail.
- [x] execution trace dengan source location statement ke stderr.
- [x] linter untuk deklarasi tak terpakai, shadowing, dan arity yang dapat diperiksa.

**kriteria selesai:**

- [x] setiap tool punya command CLI, dokumentasi, dan tes input/output.
- [x] tooling menggunakan parser/runtime yang sama dan tidak mengimplementasikan ulang grammar.

### tahap 8: static analysis dan fitur lanjutan

**tujuan:** menambahkan pemeriksaan tipe yang ketat dan mengevaluasi fitur lanjutan setelah fondasi bahasa lebih matang.

**rencana tipe data wajib:**

- [ ] setiap deklarasi variable wajib menyebut tipe secara eksplisit; tipe tidak otomatis disimpulkan dari nilai awal.
- [ ] evaluasi syntax anotasi tipe. kandidat awal: `let age: number = 18;`; syntax ini belum menjadi kontrak bahasa.
- [ ] validasi nilai awal dan setiap assignment terhadap tipe deklarasi; ketidakcocokan harus menghasilkan error yang jelas, bukan konversi diam-diam.
- [ ] tetapkan tipe dasar yang didukung (`number`, `string`, `boolean`, `null`) dan desain tipe array/object, termasuk apakah collection perlu generic seperti `array<number>`.
- [ ] tetapkan cara menyatakan nilai nullable dan aturan kompatibilitas `null` dengan tipe lain.
- [ ] tentukan apakah parameter dan return function juga wajib bertipe; rencana awal membatasi kewajiban ke variable, lalu mengevaluasi signature function secara terpisah.
- [ ] siapkan diagnostik yang menunjukkan nama variable, tipe yang diharapkan, dan tipe aktual.
- [ ] rancang strategi migrasi untuk source `.gts` yang sudah ada sebelum kewajiban tipe diberlakukan; perubahan ini berpotensi breaking.
- [ ] tambah tes untuk deklarasi tanpa tipe, initializer salah tipe, assignment salah tipe, collection, nullable value, serta import/export antar-module.

type system wajib ini adalah arah yang diminta untuk rencana pengembangan, tetapi belum diimplementasikan. detail syntax, cakupan tipe, dan strategi migrasi harus ditetapkan sebelum perubahan parser/runtime dimulai.

**opsi yang perlu dievaluasi:**

- struct/record dan enum sebelum class/inheritance.
- operator assignment seperti `+=` dan ternary.
- concurrency/asynchronous I/O.
- sandbox atau permission controls untuk filesystem, HTTP, dan process.

fitur lanjutan selain rencana tipe wajib belum menjadi komitmen implementasi. sebelum dipilih, ukur kebutuhan pengguna dan pastikan desain tidak membuat interpreter serta standard library terlalu kompleks.

## hal yang sengaja belum diprioritaskan

- class/inheritance dan sistem OOP penuh.
- package registry publik.
- concurrency dan async syntax.
- optimizer/JIT.
- implementasi type system wajib sebelum fondasi collection, error handling, dan strategi migrasi siap.

fitur-fitur tersebut punya biaya desain/runtime yang tinggi. module lokal, collection, scope, error handling, dan test/tooling memberi manfaat lebih langsung untuk bahasa scripting.

## aturan kualitas untuk setiap perubahan

- tambah regression test yang gagal sebelum perbaikan/fitur.
- jalankan `go test ./...`, `go vet ./...`, dan `go test -race ./...` untuk perubahan runtime/parser yang relevan.
- jalankan semua contoh `.gts` dan tes CLI untuk perubahan sintaks, builtin, atau command.
- update README dengan sintaks/API yang benar-benar sudah tersedia; jangan dokumentasikan roadmap sebagai fitur aktif.
- untuk perubahan semantik yang breaking, tulis migration note di `CHANGELOG.md`.
- ukur coverage sebagai sinyal area yang belum dites, bukan target persentase yang mengalahkan kualitas tes.

## urutan implementasi yang disarankan

1. kontrak semantik dan scope (tahap 0).
2. mutasi collection dan operasi dasar (tahap 1).
3. iterasi collection dan JSON decode (tahap 2).
4. string utilities dan function ergonomics (tahap 3).
5. error handling (tahap 4).
6. package resolver dan konfigurasi project (tahap 5; module lokal sudah tersedia).
7. CLI/system library (tahap 6).
8. REPL dan tooling (tahap 7).
9. evaluasi fitur advanced dari kebutuhan nyata (tahap 8).
