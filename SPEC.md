# spesifikasi geats

dokumen ini menjelaskan perilaku yang saat ini diimplementasikan di geats 0.13.0. ini adalah spesifikasi kondisi sekarang, bukan daftar janji fitur masa depan. rencana fitur ada di `ROADMAP.md`.

## 1. program dan CLI

- source geats menggunakan ekstensi `.gts`.
- baris pertama source boleh memakai shebang `#!...`; lexer mengabaikan isinya sampai akhir baris, termasuk jika file dijalankan langsung oleh OS dengan interpreter yang sesuai.
- CLI menjalankan program dengan `geats file.gts` atau `geats run file.gts`.
- `geats start [-- args...]` membaca `geats.yaml` di working directory saat ini dan menjalankan file `.gts` dari field `entry`. field tersebut wajib, relatif terhadap project, serta harus menunjuk file regular yang tetap berada di dalam project setelah resolusi symlink. YAML harus berisi satu document dan tidak boleh memiliki field yang tidak dikenal. argumen program harus mengikuti `--`. command tidak mencari manifest di parent directory; error CLI memakai kode `E0001` dan status non-zero.
- manifest project minimal berbentuk `entry: src/main.gts`; field lain saat ini ditolak.
- `geats -e <code> [args...]` menjalankan kode inline; argument setelah code diteruskan ke `std.os.args()`.
- `geats --check`/`-c` hanya parse syntax tanpa mengeksekusi source atau me-resolve import. input dapat berupa file/pola; tanpa path hanya file `.gts` di working directory langsung yang diperiksa. `-r` menyertakan subdirectory. error mempertahankan kode dan lokasi source, dan status proses non-zero jika ada file invalid.
- argumen setelah file source diteruskan ke `std.os.args()`.
- runtime menyediakan variable `__file` berisi filename source yang sedang dieksekusi.
- `geats --help` dan `geats -h` menampilkan panduan CLI dalam bahasa inggris.
- `geats --version` menampilkan versi CLI.
- `geats serve` meng-host file statis dari directory saat ini. `--directory`/`-d`, `--bind`/`-b`, dan `--port`/`-p` memilih folder, alamat bind, dan port; `--debug-mode` mengaktifkan instrumentasi browser tanpa alias pendek. default-nya `.`, `127.0.0.1`, dan `8080`. port `0` memilih port ephemeral.
- server mengutamakan `index.html` untuk directory dan menampilkan directory listing jika tidak ada; file yang tidak ditemukan mengembalikan 404. server menerima GET dan HEAD sesuai perilaku `net/http.FileServer`.
- `geats serve` mencetak alamat startup dan setiap request ke stdout. dalam debug mode, HTML mendapat instrumentasi error JavaScript, `console.log`/`warn`/`error`, dan fetch/XHR; log console sukses masuk stdout, sedangkan error JavaScript dan jaringan masuk stderr. instrumentasi menghilangkan query string dan tidak membaca body/header request; mode ini opt-in.
- error lexer, parser, runtime, module, dan pemanggilan standard library menampilkan pesan bahasa inggris dengan kode dan lokasi filename/baris/kolom jika tersedia. error runtime juga menampilkan stack trace function dalam baris teks biasa. output berwarna merah pada terminal interaktif; warna nonaktif untuk output non-terminal atau jika `NO_COLOR` diatur. error yang tidak ditangani menghentikan program.

kode error yang digunakan CLI:

| kode | kategori |
|---|---|
| `E0001` | CLI |
| `E1001` | lexical |
| `E2001` | syntax |
| `E3001` | runtime |
| `E4001` | module/import |
| `E5001` | standard library |
| `E9001` | internal |

## 2. lexical dan sintaks dasar

- whitespace tidak signifikan untuk pemisahan statement; semicolon (`;`) opsional.
- komentar satu baris dimulai dengan `//`, sedangkan komentar blok dimulai dengan `/*` dan berakhir pada `*/`. komentar blok tidak bersarang.
- identifier dimulai dengan huruf atau `_`, lalu dapat berisi huruf, digit, dan `_`.
- string memakai tanda kutip ganda. escape yang dikenali: `\n`, `\r`, `\t`, `\\`, dan `\"`.
- template string memakai backtick; `${expression}` mengevaluasi expression geats dan menggabungkan hasilnya ke string. `\${` menghasilkan teks literal `${`; backslash escapes `\n`, `\r`, `\t`, `\\`, dan `` \` `` juga didukung.
- angka disimpan sebagai `float64`.
- literal boolean adalah `true`/`false`; literal kosong adalah `null`.
- array memakai `[]`; object memakai `{ key: value }` atau `{ "key": value }`.

contoh deklarasi:

```geats
let name = "geats";
let values = [1, 2, 3];
let config = { enabled: true, "label": "demo" };

function greet(person) {
    return "halo, " + person;
}
```

## 3. statement dan kontrol alur

- variable dideklarasikan dengan `let name = expression`.
- assignment mendukung variable dan target collection: `name = value`, `items[index] = value`, dan `object.key = value`. `+=` dan `-=` menerima target yang sama; `+=` mengikuti perilaku `+` (penjumlahan angka atau konkatenasi jika salah satu operand string), sedangkan `-=` numerik. target property/index dan expression RHS masing-masing dievaluasi sekali. assignment collection dapat bersarang, misalnya `data.user.tags[0] = "go"`.
- function bernama memakai parameter positional. parameter default ditulis `name = expression` dan hanya boleh muncul setelah semua parameter wajib.
- default parameter dievaluasi saat function dipanggil tanpa argumen tersebut, berurutan dari kiri ke kanan di environment function; default dapat membaca parameter sebelumnya dan closure. argumen eksplisit `null` tidak mengaktifkan default.
- function mendukung closure, recursion, function expression `function(params) { ... }`, dan `return expression`. `return;` atau `return` sebelum akhir block mengembalikan `null`.
- lambda/function expression menangkap environment saat dibuat. tidak ada implicit `this` atau nama rekursif khusus untuk lambda; gunakan function declaration bernama untuk recursion.
- conditional memakai `if`, `else if`, dan `else`.
- `while condition { ... }` mengulang selama condition truthy.
- `for name in start..end { ... }` mengiterasi range integer inklusif. range menurun didukung. batas fractional dipotong menuju nol; hasil konversi harus finite dan muat dalam signed integer runtime, kalau tidak runtime menghasilkan error.
- `for item in array { ... }` mengiterasi nilai array. `for index, item in array { ... }` mengikat index 0-based dan nilai.
- `for key, value in object { ... }` mengiterasi pasangan object berdasarkan key dalam urutan alfabetis yang deterministik. iterasi object wajib menggunakan dua variable.
- ekspresi iterable dievaluasi sekali dan loop mengambil snapshot dangkal sebelum iterasi dimulai. perubahan struktur atau assignment elemen selama loop tidak mengubah daftar elemen/pasangan yang sedang diiterasi; nilai array/object bersarang tetap berbagi reference.
- loop collection hanya menerima array atau object. string dan tipe lain menghasilkan runtime error. variable loop mengikuti aturan scope yang sama dengan loop range dan tidak membuat block scope baru.
- `break` dan `continue` berlaku untuk loop terdekat; label loop belum ada.
- block tidak membuat scope variable baru. function membuat environment lokal yang mewarisi closure-nya.
- assignment ke nama yang belum ada membuat variable di environment saat ini.
- `import` dan `export` hanya boleh berada di top-level.
- `export` hanya mendukung deklarasi `let` dan `function`.
- `throw expression;` melempar nilai expression; `throw` tanpa expression tidak valid.
- `try { ... } catch (error) { ... }` menangkap nilai yang dilempar dan error runtime/library synchronous.
- blok `catch` membuat environment lokal; nama parameter catch tidak bocor ke environment luar.
- error runtime/library di `catch` berupa object dengan `type`, `message`, `code`, `file`, `line`, `column`, dan `stack`. field lokasi yang tidak tersedia bernilai `null`; `stack` adalah array frame `{ function, file, line, column, location }`, dengan `location` bernilai `"call"` atau `"definition"`.
- nilai yang dilempar program diterima `catch` apa adanya, tanpa dibungkus.
- `finally` opsional dan dapat dipakai setelah `try` saja atau setelah `catch`. bloknya selalu dijalankan saat keluar dari `try`/`catch`, termasuk karena `return`, `break`, `continue`, atau error.
- jika `finally` melempar nilai atau menghasilkan error/control flow baru, hasil itu menggantikan error/control flow yang sedang berjalan.
- `throw error;` dari `catch` melempar ulang object error dan mempertahankan kode serta lokasi asalnya.
- error lexical/syntax terjadi sebelum runtime; tidak bisa ditangkap. error import top-level dan error dari callback HTTP asynchronous juga tidak bisa ditangkap oleh `try` script. error callback HTTP yang tidak tertangani tetap dicatat ke stderr dengan kode, lokasi, dan stack trace, lalu request menerima status 500.
- jika penutupan resource gagal setelah error utama, diagnostik utama tetap dipertahankan dan error cleanup dilaporkan sebagai baris tambahan.

## 4. expression dan nilai

tipe nilai: number, string, boolean, `null`, array, object, dan function.

`typeOf(value)` mengembalikan nama tipe sebagai string: `"number"`, `"string"`, `"boolean"`, `"null"`, `"array"`, `"object"`, atau `"function"`. server/database handles dikategorikan sebagai `"object"`. function menerima tepat satu argument.

operator dari precedence terendah ke tertinggi:

1. `||`
2. `&&`
3. `==`, `!=`
4. `<`, `<=`, `>`, `>=`
5. `+`, `-`
6. `*`, `/`, `%`
7. unary `!`, `+`, `-`
8. pemanggilan function, property (`.`), dan index (`[]`)

operator binary pada precedence yang sama dievaluasi dari kiri ke kanan. `&&` dan `||` short-circuit serta menghasilkan boolean.

perilaku nilai:

- `+` menjumlahkan angka; jika salah satu operand string, keduanya diformat dan digabung sebagai string. `+=` memakai aturan yang sama.
- operator aritmatika menerima angka; implementasi saat ini juga mengonversi `false` menjadi 0 dan `true` menjadi 1 untuk operasi yang meminta angka. `-=` menerima perilaku konversi numerik yang sama.
- pembagian dan modulo dengan nol menghasilkan error.
- perbandingan dua string bersifat lexicographic; perbandingan selain itu memerlukan operand numeric.
- equality membandingkan nilai numeric, `null`, dan struktur array/object secara mendalam.
- truthiness: `null`, `false`, angka 0, dan string kosong adalah false; nilai lain adalah true.
- array dan string menerima index integer non-negatif. string di-index berdasarkan Unicode code point. index yang tidak valid saat membaca menghasilkan `null`.
- collection helpers adalah builtin global dan tidak membutuhkan import.
- object di-index dengan key; key yang tidak ada menghasilkan `null`.
- assignment ke array hanya bisa mengganti elemen yang sudah ada. index harus berupa number integer non-negatif; index fractional, negatif, bukan angka, atau di luar batas menghasilkan error. assignment tidak memperpanjang array.
- assignment ke object menambah key baru atau mengganti nilai key yang ada. property notation (`object.name`) dan index notation (`object[key]`) sama-sama didukung; nilai index object diformat menjadi key string, konsisten dengan pembacaan object.
- mutation nested mengubah array/object yang sama, sehingga alias variable dan function yang menerima collection melihat perubahan tersebut. target mutation harus berupa variable atau rangkaian property/index yang berawal dari variable; pemanggilan function, literal, dan scalar bukan target assignment.
- `push(array, value)` menambahkan elemen ke array yang sama dan mengembalikan panjang baru. `pop(array)` menghapus dan mengembalikan elemen terakhir; array kosong menghasilkan `null`.
- `contains(array, value)` menguji equality mendalam. `join(array, separator?)` menggabungkan nilai yang diformat; separator default adalah koma.
- `slice(array, start, end?)` menghasilkan shallow copy dengan batas akhir eksklusif. index negatif dihitung dari akhir array, batas di-clamp ke panjang array, dan `end` sebelum `start` menghasilkan array kosong.
- `keys(object)` dan `values(object)` menghasilkan array dalam urutan key alfabetis yang sama. `hasKey(object, key)` mengecek key setelah diformat menjadi string, sama seperti akses object dengan index.
- property/index assignment hanya berlaku untuk object dan array; string, server handle, database handle, dan nilai lain tidak dapat dimutasi lewat assignment.
- string, array, dan object memiliki property `length` (lookup property ini tidak membedakan kapitalisasi). untuk string, length menghitung Unicode code point, bukan grapheme cluster.
- property/key object yang tidak ada menghasilkan `null`.
- function expression dapat disimpan ke variable, dikembalikan dari function, dan diteruskan sebagai argument. arity memeriksa jumlah argument terhadap parameter wajib dan jumlah maksimum; variadic parameter belum tersedia.

### `std:string`

seluruh fungsi berikut memerlukan string sebagai input dan mengembalikan error `E5001` jika jumlah atau tipe argument tidak sesuai:

- `std.string.contains(text, search)`, `startsWith(text, prefix)`, dan `endsWith(text, suffix)` menghasilkan boolean.
- `std.string.split(text, separator)` menghasilkan array string. separator kosong memisahkan berdasarkan Unicode code point; separator lain dipisahkan secara literal, termasuk hasil kosong yang berurutan.
- `std.string.trim(text)` menghapus whitespace Unicode di awal dan akhir.
- `std.string.replace(text, old, new)` mengganti semua kemunculan literal `old` dengan `new`.
- `std.string.lower(text)` dan `upper(text)` mengubah kapitalisasi menggunakan pemetaan Unicode Go.
- `std.string.substring(text, start, end?)` menggunakan index Unicode code point, start inklusif, end eksklusif, end default panjang string. index negatif dihitung dari akhir; batas di-clamp ke panjang string; end sebelum start menghasilkan string kosong. index harus berupa integer finite.
- operasi Unicode menghitung code point, bukan grapheme cluster; karakter gabungan atau emoji berurutan dapat dihitung sebagai beberapa unit.

### `std:uuid`, `std:regex`, dan `std:base64`

- `std.uuid.generate()` tidak menerima argument dan menghasilkan UUID v4 dalam format hexadecimal lowercase canonical. byte UUID berasal dari cryptographic randomness.
- `std.regex.match(text, pattern)` menerima dua string dan menghasilkan boolean. `std.regex.replace(text, pattern, replacement)` menerima tiga string dan mengganti semua match; replacement mendukung capture expansion `$1`, `$2`, dan seterusnya. syntax pattern mengikuti Go RE2, yang tidak mendukung lookaround atau backreference pattern. pattern invalid menghasilkan error `E5001`.
- `std.base64.encode(text)` dan `std.base64.decode(text)` menerima satu string, memakai Base64 standar RFC 4648 dengan padding, dan mengembalikan string. decode invalid menghasilkan error `E5001`.

### `std:url`

- `std.url.parse(value)` menghasilkan object `scheme`, `opaque`, `host`, `hostname`, `port`, `path`, `rawQuery`, `fragment`, `query`, dan optional `username`/`password`. nilai query tunggal menjadi string; key berulang menjadi array string.
- `std.url.resolve(base, reference)` memerlukan base URL absolute dan menghasilkan URL hasil resolusi RFC.
- `std.url.queryEncode(object)` menerima scalar string/angka/boolean/null atau array scalar; key query diurutkan dan nilai array menjadi key berulang. `queryDecode(text)` menerima query dengan atau tanpa `?`, menghasilkan string untuk nilai tunggal dan array untuk nilai berulang.

### `std:csv`

- parser/encoder memakai aturan quoting CSV RFC 4180, dengan batas input/output 10 MiB, 100.000 row, dan 250.000 cell saat parsing.
- `std.csv.parse(text)` menghasilkan array array string. `parseObjects(text)` memakai row pertama sebagai header, menolak header duplikat dan jumlah kolom row yang tidak sama.
- `std.csv.encode(rows)` menerima array row berupa array scalar. `encodeObjects(headers, rows)` menerima array header string dan array object; semua header wajib tersedia di setiap row. nilai scalar diformat menjadi teks.
- `std.csv.parseTable(text, options?)` menghasilkan `{headers, rows}` dengan header sesuai urutan CSV dan value string secara default. `numberColumns` opsional mengonversi kolom yang disebutkan menjadi number finite (`float64`); data lain, termasuk ID seperti `"001"`, tetap string.
- `std.csv.castTable(table, {numberColumns})` menerapkan konversi yang sama ke table dari format lain; kolom yang diminta wajib ada. `std.csv.encodeTable(table)` memakai urutan `headers` dan menolak row yang kolomnya tidak konsisten.

### `std:yaml`

- `std.yaml.parse(text)` membaca satu dokumen YAML hingga 10 MiB; `encode(value)` menghasilkan YAML maksimal 10 MiB.
- nilai yang didukung adalah object dengan key string, array, string, number finite, boolean, dan `null`. angka menjadi `float64`; timestamp dan scalar tag khusus lain ditolak. duplicate key, key non-string, banyak dokumen, siklus alias, lebih dari 100.000 node, dan nesting di atas 100 level ditolak.
- `std.yaml.encode(value)` juga menolak object/array cyclic, lebih dari 100.000 node, dan nesting di atas 100 level.
- `std.yaml.parseTable(text)` menerima satu mapping atau sequence of mappings dan menghasilkan `{headers, rows}`. Header mengikuti urutan mapping pertama; row berikutnya wajib memiliki kolom yang sama. Tipe scalar YAML dipertahankan.
- `std.yaml.encodeTable(table)` menulis row sebagai sequence of mappings sesuai urutan `headers`, tanpa mengubah perilaku `encode(value)` yang lama.

### `std:xml`

- `std.xml.parse(text)` mengembalikan element tree berurutan `{name, namespace, attributes, children}`. attributes adalah object string; nama attribute namespaced ditulis dalam bentuk `{namespace-uri}local`. element children mempertahankan urutan; text/CDATA menjadi node `{text}`. XML comments dan processing instructions diabaikan; directives/DOCTYPE ditolak.
- `std.xml.encode(node)` menerima bentuk tree yang sama dan menghasilkan XML tanpa XML declaration. ukuran input/output maksimum 10 MiB, jumlah node maksimum 100.000, dan kedalaman maksimum 256 level.

### `std:zip`

- `std.zip.create(archivePath, entries)` menerima array `{source, name}`; `source` harus file biasa, `name` harus path arsip relatif yang bersih dan tidak duplikat. `extract(archivePath, destination)` mengekstrak file/directory ke destination dan tidak menimpa file yang sudah ada.
- symlink, special file, duplicate entry, absolute path, backslash, drive path, traversal component, serta konflik file/directory ditolak. hasil ekstrak dibatasi 10.000 entry dan 100 MiB; file ZIP maksimum 128 MiB. path destination tetap dipastikan berada di dalam root ekstraksi. file yang sudah ada tidak ditimpa; jika ekstraksi gagal, file yang sempat berhasil ditulis sebelumnya dapat tetap berada di destination.

## 5. modules dan import

module lokal mengekspor deklarasi dengan `export let` atau `export function`. declaration yang tidak diekspor private.

```geats
import { add as sum } from "./math.gts";
import math from "./math.gts";

sum(2, 3);
math.add(2, 3);
```

import yang tersedia:

- named import, termasuk alias: `import { add as sum } from "./math.gts";`
- namespace import: `import math from "./math.gts";`
- standard module: `import std from "std:math";`

`ProjectModuleResolver` menerima path relatif (`./`, `../`) atau absolut melalui `FileModuleResolver`, serta package specifier bare seperti `"greeting"`. ekstensi `.gts` untuk path module lokal boleh dihilangkan. path relatif dihitung dari file yang meng-import. module di-cache berdasarkan identitas file untuk satu eksekusi program; import berulang tidak menjalankan ulang module. cyclic import menghasilkan error. import dievaluasi pada posisi statement, bukan hoisted. import mengikat nilai export saat itu; binding scalar bukan live binding.

package lokal dicari dari `<working-directory>/.geats_modules/<specifier>/manifest.yaml`. manifest YAML memiliki field wajib:

```yaml
name: greeting
entry: src/main.gts
```

`name` harus sama dengan nama package pada specifier; `entry` harus menunjuk file `.gts` di dalam direktori package. `version` dan `description` opsional dan belum digunakan untuk resolusi dependency. package entry dieksekusi seperti module lokal, sehingga named import, namespace import, export, nested relative import, cache, dan deteksi siklus berlaku sama. path entry yang keluar dari folder package ditolak.

dependency Git project dideklarasikan di `modules.yaml`:

```yaml
dependencies:
  csv:
    git: "https://git.example.org/geats/csv.git"
    ref: "v1.2.0"
  utils:
    git: "ssh://git@git.example.org/team/geats-libs.git"
    ref: "main"
    subdir: "packages/utils"
```

dependency HTTPS/SSH diunduh saat package di-import. repository atau `subdir` harus berisi `manifest.yaml` dengan `name` yang sama dengan dependency dan entry `.gts`. dependency transitif dideklarasikan di `modules.yaml` milik package. `modules.lock.yaml` mengunci commit dan SHA-256 package tree; package yang bernama sama tetapi punya sumber, ref, atau subdir berbeda ditolak. cache Git berada di `.geats_modules/.cache/`. URL HTTPS tidak boleh menyertakan kredensial; akses SSH memakai agent dan host key dari `known_hosts`. submodule Git dan symlink dalam package tidak didukung. batas package adalah 100.000 file dan 128 MiB. nama file TOML dan nama file konfigurasi module lama ditolak; konfigurasi package hanya mendukung YAML.

specifier `std:*` diproses oleh registry internal. beberapa standard module yang di-import dengan nama `std` digabung di namespace tersebut, misalnya `std.math` dan `std.fs`. nama export bentrok akan menghasilkan error.

registry eksternal dan pencarian/solusi versi belum tersedia; ref Git ditentukan eksplisit dalam `modules.yaml`. package yang tidak dideklarasikan tetap bisa disediakan manual di `.geats_modules`. `ModuleResolver` dan `RunWithResolver` merupakan extension point bagi strategi resolver lain.

## 6. standard library

`input(...)` dan `print(...)` adalah fitur inti global, bukan bagian dari standard module. standard library lainnya harus di-import secara eksplisit.

### input/output terminal

- `input(prompt?)` membaca satu baris dari stdin. argumen prompt opsional diformat dan ditulis ke stdout tanpa newline sebelum pembacaan.
- newline di akhir baris dihapus, tetapi whitespace lain dipertahankan. baris terakhir dikembalikan meskipun EOF terjadi sebelum newline; pemanggilan berikutnya pada EOF mengembalikan `null`.
- error selain EOF saat membaca stdin dikembalikan sebagai runtime error.
- `exit(code)` menghentikan eksekusi dengan status integer 0–255. `catch` tidak menangkap sinyal exit, tetapi `finally` tetap dijalankan; setelah itu runtime menutup server dan database sebelum CLI mengembalikan status. jika cleanup gagal, CLI melaporkan error dan keluar dengan status 1.
- `print(...)` dan `print.out(...)` menulis ke stdout dengan newline.
- `print.err(...)` menulis ke stderr.
- argumen output diformat lalu digabung dengan spasi.

### `std:math`

`abs`, `ceil`, `floor`, `sqrt`, `sin`, `cos`, `tan`, `min`, `max`, `clamp`, dan `lerp`.

### `std:fs`

`readFile`, `writeFile`, `exists`, `isFile`, `isDir`, `fileSize`, `mkdir`, `remove`, `copyFile`, `moveFile`, dan `listDir`.

- `writeFile` membuat parent directory bila diperlukan.
- `mkdir` membuat directory beserta parent.
- `remove` menghapus path menggunakan perilaku recursive `RemoveAll`.
- `listDir(path?)` default ke `"."` dan menghasilkan array object `{ name, dir }`.
- path relatif dihitung dari working directory proses saat operasi dilakukan; perubahan oleh `std.os.chdir()` berlaku untuk operasi selanjutnya.
- `exists`, `isFile`, dan `isDir` menghasilkan `false` hanya jika path tidak ada; error `stat` lainnya diteruskan ke script.

### `std:path`, `std:json`, `std:env`, `std:time`

- `std.path.join(...)` menggabungkan path sesuai aturan OS host; `std.path.basename(path)` mengembalikan komponen terakhir path sesuai aturan OS host. trailing separator diabaikan, path kosong menghasilkan `"."`, dan path root tetap menghasilkan separator root.
- `std.json.encode(value)` mengembalikan JSON string.
- `std.json.decode(text)` menerima tepat satu string JSON dan menghasilkan nilai Geats yang sesuai. JSON array menjadi array Geats; object menjadi object; number menjadi number runtime (`float64`); string, boolean, dan `null` dipertahankan. Nilai bersarang juga dikonversi secara rekursif.
- input JSON invalid atau argumen dengan tipe/jumlah salah menghasilkan error standard library (`E5001`), bukan `null`. error syntax JSON menyertakan byte offset dari decoder jika tersedia.
- `std.env.get(name, fallback?)` membaca environment variable; jika tidak ada, mengembalikan fallback atau string kosong.
- `std.time.now()` menghasilkan Unix timestamp dalam detik.

### `std:mcp`

`std.mcp.protocolVersion` berisi versi spesifikasi MCP `2025-11-25`. Module ini menyediakan building block JSON-RPC 2.0, JSON Schema, dan stdio; tidak menjalankan handshake, registrasi tool/resource/prompt, routing, atau server MCP otomatis.

- `parse(text)` menerima satu object pesan JSON-RPC 2.0 (request, notification, atau response), memvalidasi bentuk dasar JSON-RPC, lalu mengembalikan object Geats. Input JSON invalid menyertakan byte offset jika tersedia. JSON-RPC batch tidak didukung.
- `encode(message)` memvalidasi satu pesan JSON-RPC lalu mengembalikan JSON string.
- `request(id, method, params?)`, `notification(method, params?)`, `response(id, result)`, dan `error(id, code, message, data?)` membentuk object pesan JSON-RPC. ID harus string, number, atau `null`; params harus object atau array. `error` membuat response error dengan integer code dan message string.
- `read()` membaca satu baris dari stdin, mem-parse dan memvalidasi pesannya; EOF tanpa data mengembalikan `null`. `write(message)` memvalidasi pesan dan menulis JSON satu baris ke stdout. Ini adalah helper framing untuk stdio MCP; saat memakai stdio, jangan tulis log biasa ke stdout.
- `schema.string(options?)`, `number(options?)`, `integer(options?)`, dan `boolean(options?)` membuat JSON Schema bertipe. `array(items, options?)`, `object(properties, required?, options?)`, dan `enum(values, options?)` membantu membangun schema komposit. Options adalah object keyword JSON Schema tambahan; tidak dapat mengoverride keyword inti (`type`, `items`, dan seterusnya). Object schema default menetapkan `additionalProperties: false`; required hanya boleh berisi nama property yang terdefinisi.
- untuk transport HTTP atau alur khusus, gunakan `parse` dan `encode` bersama `std:http`; module tidak mengimplementasikan transport Streamable HTTP.

### `std:os`

- `std.os.run(program, args, options?)` menjalankan executable secara synchronous dan tanpa shell. `args` adalah array string; option yang tersedia hanya `cwd`.
- hasil `run` adalah object `{ exitCode, stdout, stderr }`. exit code non-zero tetap menjadi result; error saat executable tidak dapat dimulai menjadi runtime error. environment proses anak diwariskan dari proses geats.
- `std.os.cwd()` mengembalikan working directory proses.
- `std.os.chdir(path)` mengubah working directory proses geats.
- `std.os.args()` mengembalikan array argumen program setelah nama file source.
- `std.os.platform` dan `std.os.arch` berisi nilai platform dan arsitektur Go host.

### `std:sqlite`

SQLite memakai driver pure-Go agar binary tetap bisa dibangun dengan `CGO_ENABLED=0`. `std.sqlite.open(path)` membuka atau membuat file database; `":memory:"` membuat database in-memory.

- database handle menyediakan `exec(query, params?)`, `query(query, params?)`, `begin()`, dan `close()`.
- parameter query di-bind secara positional dengan placeholder SQLite `?`. parameter yang didukung: `null`, boolean, angka, dan string. array/object tidak otomatis di-serialize; gunakan `std.json.encode()` jika ingin menyimpan JSON.
- `exec` menghasilkan object `lastInsertId` dan `rowsAffected`.
- `query` menghasilkan array object; nama kolom menjadi key. SQLite `NULL`, angka, dan text menjadi tipe Geats yang sesuai; integer SQLite dikonversi ke number `float64`, sehingga integer yang sangat besar dapat kehilangan presisi. nilai BLOB dikembalikan sebagai base64 string.
- `begin()` menghasilkan transaction handle dengan `exec`, `query`, `commit`, dan `rollback`. gunakan transaction handle untuk semua query/exec selama transaksi aktif; operasi melalui database handle saat transaksi aktif menghasilkan error.
- satu database handle hanya mendukung satu transaksi aktif. transaksi yang belum di-commit/rollback otomatis di-rollback saat runtime menutup database.
- database yang belum ditutup eksplisit otomatis ditutup saat program selesai, termasuk saat program berakhir dengan error.

### HTTP: `std:HttpReq`, `std:httpServer`, `std:http`

`std:HttpReq` menyediakan `std.HttpReq(method, url, body?, headers?, options?)`. body array/object dikirim sebagai JSON; body lain diformat sebagai teks. hasilnya object dengan `status`, `body`, `ok`, `headers`, dan `headerValues`. `headers` mempertahankan kompatibilitas dengan mengembalikan nilai pertama; `headerValues` menyimpan semua nilai untuk setiap nama header sebagai array.

timeout default adalah 60 detik dan batas response default 16 MiB. options object menerima `timeoutMs` dari 1 sampai 300000 dan `maxResponseBytes` dari 1 sampai 67108864. response yang melebihi batas menghasilkan error, bukan dipotong diam-diam.

`std:httpServer` menyediakan `std.HttpServer(port, handler, host?)`. host default adalah `127.0.0.1`; port 0 meminta port ephemeral. handle server memiliki `address`, `port`, dan `close()`. server menangani request sampai ditutup atau proses menerima `SIGINT`/`SIGTERM`.

handler menerima object request berisi `method`, `path`, `rawQuery`, `query`, `headers`, `headerValues`, `body`, dan `remoteAddr`. `headers` berisi nilai pertama, sedangkan `headerValues` mempertahankan seluruh nilai header. ukuran request body maksimum 1 MiB. handler dapat mengembalikan string, object response dengan `status`/`headers`/`body`, atau `null`.

`std:http` menggabungkan export `HttpReq` dan `HttpServer`.

### SMTP: `std:mail`

`std:mail` menyediakan `std.mail.send(config)` untuk mengirim email secara synchronous. `host`, `from`, `to`, `subject`, dan sedikitnya salah satu dari `text` atau `html` wajib diisi. `to` menerima satu alamat email atau array alamat email; jika `text` dan `html` keduanya tersedia, keduanya dikirim sebagai `multipart/alternative`.

**status: eksperimental.** pengiriman telah diuji terhadap server SMTP lokal, tetapi belum berhasil diverifikasi ke provider SMTP eksternal. perilaku produksi belum terjamin dan fitur ini mungkin masih memiliki cacat.

- SMTP selalu memakai TLS: port 587 (default) harus mendukung STARTTLS, sedangkan port 465 memakai TLS langsung. koneksi tanpa enkripsi tidak didukung.
- autentikasi opsional; `username` dan `password` harus diberikan bersama. gunakan environment variable untuk menyimpan kredensial, bukan source code.
- `timeoutMs` default 30000 dan menerima integer 1 sampai 300000.
- `attachments` menerima array object `{ path, filename?, contentType? }`. path relatif mengacu ke working directory proses. batasnya 20 file, 10 MiB per file, dan 20 MiB total.
- fungsi mengembalikan `null` saat berhasil dan error saat validasi atau pengiriman gagal.

## 7. batasan yang belum diimplementasikan

- package registry, pencarian/solusi versi otomatis, dan namespace import package bawaan.
- built-in konversi umum (`string`, `number`); kebijakan konversinya belum ditetapkan.
- string iteration langsung; iterasi collection hanya mendukung array dan object.
- variadic parameter dan method syntax untuk string/array/object.
- block scope lexical, class, exception handling, static type system, dan concurrency syntax.
- API akses stdin umum selain `input()` dan helper khusus `std.mcp.read()`.
- pengaturan permission/sandbox untuk filesystem, proses, dan HTTP.

## 8. tooling CLI

- `geats repl` menjalankan session persistent dengan multi-line input; error pada input tidak menghentikan sesi. `:help` dan `:quit` tersedia.
- `geats fmt [--check]` memakai parser/AST, menerapkan format kanonis yang idempotent, dan mempertahankan komentar `//` serta `/* ... */` sebagai komentar tersendiri.
- `geats lint` melaporkan deklarasi tak terpakai (`L1001`), shadowing/redeclaration (`L1002`), dan arity yang dapat diperiksa (`L1003`).
- `geats test` menjalankan file `*_test.gts` atau `test_*.gts` secara terpisah; `assert(condition, message?)` hanya tersedia selama test.
- `geats trace <file.gts>` menjalankan program dan menulis lokasi statement yang dieksekusi ke stderr.
- `geats -e <code> [args...]` menjalankan kode inline dan meneruskan argument ke `std.os.args()`.
- `geats --check`/`-c [file-or-pattern...]` hanya memvalidasi syntax, tidak menjalankan program atau me-resolve import. tanpa path, hanya `.gts` langsung di working directory; `-r` menyertakan subdirectory. error mengandung file, line, column, dan kode; status keluar non-zero bila ada file invalid.
