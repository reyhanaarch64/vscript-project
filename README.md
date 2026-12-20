# geats

geats adalah bahasa scripting general-purpose yang ringan, ditulis dengan go. geats punya variable, function, array, object, conditional, loop, input/output inti tanpa import, serta standard library untuk math, string, URL, XML, CSV, YAML, ZIP, regex, UUID, Base64, filesystem, json, environment variable, proses, SQLite, dan HTTP.

## build

butuh go 1.23 atau lebih baru.

```sh
./build.sh
```

binary dibuat di `dist/geats`. geats tidak membutuhkan ffmpeg, freetype, clang, atau dependency native.

## instalasi

untuk memasang atau memperbarui binary resmi:

```sh
curl -fsSL https://geats-lang.vercel.app/install.sh | sh
```

jalankan ulang installer ini untuk memasang versi terbaru ke `~/.local/bin` (atau `$PREFIX/bin` di Termux).

## jalankan program

```sh
./dist/geats examples/hello.gts
./dist/geats --help
```

atau langsung dengan go:

```sh
go run ./cmd/geats examples/hello.gts
```

file source geats menggunakan ekstensi `.gts`. baris pertama boleh berisi shebang `#!`, misalnya `#!/usr/bin/env geats`, agar script bisa dijalankan langsung oleh OS jika file executable dan `geats` tersedia di `PATH`.

error tampil sebagai satu baris teks, misalnya `t.gts:1:7: error E1001: unterminated string literal`. pesannya bahasa inggris dan menyertakan lokasi file/baris/kolom. warna merah aktif di terminal interaktif dan otomatis mati untuk output non-terminal atau jika `NO_COLOR` diatur. `geats --help` menampilkan panduan CLI bahasa inggris.

## contoh

```geats
function greet(name) {
    return "halo, " + name;
}

let names = ["rei", "hana"];
for i in 0..1 {
    print(greet(names[i]));
}
```

contoh lainnya tersedia di direktori [`examples`](examples). contoh backend MCP stdio:

```sh
geats examples/mcp_stdio.gts < examples/mcp_stdio.input.jsonl
```

untuk mencoba MCP melalui HTTP lokal dengan `curl`, di terminal pertama jalankan:

```sh
geats examples/mcp_http.gts
```

server hanya bind ke `127.0.0.1:8080` dan melayani endpoint `/mcp`. di terminal kedua:

```sh
sh examples/mcp_http.curl.sh
```

contoh ini menangani `initialize`, `ping`, `tools/list`, dan `tools/call` untuk tool `hello`; ini contoh minimal untuk tes lokal, bukan implementasi penuh semua opsi MCP Streamable HTTP.

contoh aplikasi web lain adalah dashboard VPS read-only dengan backend Geats dan frontend HTML/CSS/JavaScript. jalankan dari directory project:

```sh
cd examples/vps-dashboard
geats server.gts
```

buka `http://<ip-publik-vps>:8088`. dashboard menampilkan load average, memory, storage, uptime, dan info host. server bind ke `0.0.0.0:8088`; atur firewall agar port 8088 hanya bisa diakses dari IP lu karena endpoint belum memakai autentikasi. detail ada di [`examples/vps-dashboard/README.md`](examples/vps-dashboard/README.md).

## tooling

```sh
geats -e 'print("halo geats")'
geats --check main.gts
geats --check *
geats -c -r
geats repl
geats fmt [--check] <file-or-directory>...
geats lint [file-or-directory]...
geats test [file-or-directory]...
geats trace <file.gts> [args...]
geats start [-- args...]
geats serve [-d|--directory DIR] [-b|--bind ADDRESS] [-p|--port PORT] [--debug-mode]
```

`repl` mempertahankan variable, function, dan cache module antar input; blok multi-line didukung. error pada satu input tidak mengakhiri sesi. gunakan `:help` atau `:quit`.

`fmt` memformat file `.gts` menggunakan AST parser bahasa; `--check` memeriksa tanpa mengubah file. formatter idempotent dan mempertahankan komentar `//` serta `/* ... */` sebagai komentar tersendiri, sehingga komentar inline dapat berpindah ke baris berikutnya.

`lint` memeriksa deklarasi tak terpakai, shadowing, dan jumlah argumen untuk function/builtin yang diketahui. warning menghasilkan exit status 1. `test` mencari `*_test.gts` atau `test_*.gts` di direktori yang diberikan (default `.`), menjalankan tiap file di process terpisah, dan melaporkan pass/fail. `assert(condition, message?)` hanya tersedia selama test berjalan.

`trace` menjalankan script seperti biasa dan menulis lokasi setiap statement yang dieksekusi ke stderr.

`start` menjalankan entry project dari `geats.yaml` di working directory saat ini. manifest minimal:

```yaml
entry: src/main.gts
```

argumen program harus mengikuti `--`, misalnya `geats start -- --verbose`. command berhenti dengan error jika manifest atau entry tidak valid.

`serve` meng-host file statis dari direktori saat ini dan mencetak log startup serta request ke stdout. default-nya bind ke `127.0.0.1` pada port `8080`; gunakan `--bind 0.0.0.0` jika ingin menerima koneksi dari perangkat lain. direktori berisi `index.html` akan menyajikan file itu, sedangkan direktori tanpa index menampilkan listing. opsi `--debug-mode` meng-inject instrumentasi browser ke HTML untuk log `console`, JavaScript errors, dan request fetch/XHR; log console masuk stdout, sedangkan error JavaScript/jaringan masuk stderr. instrumentasi tidak mengirim query string, body, atau header request.

`-e` menjalankan kode inline; argumen setelah kode diteruskan ke `std.os.args()`. `--check`/`-c` hanya memvalidasi syntax dan tidak menjalankan program atau mengimpor module. Tanpa path, pemeriksaan mencakup file `.gts` di folder kerja saat ini; pola seperti `*` juga diterima. gunakan `-r` untuk memeriksa subfolder.

## string dan function

`typeOf(value)` mengembalikan tipe nilai sebagai string: `"number"`, `"string"`, `"boolean"`, `"null"`, `"array"`, `"object"`, atau `"function"`.

```geats
let value = ["geats"];
if typeOf(value) == "array" {
    print("value adalah array");
}
```

string helpers tersedia melalui `std:string`:

```geats
import std from "std:string";

let words = std.string.split("geats lang", " ");
let title = std.string.upper(std.string.substring(words[0], 0, 1))
    + std.string.substring(words[0], 1);
print(title, std.string.replace(words[1], "lang", "language"));
```

`substring` memakai index Unicode code point, start inklusif, end eksklusif, dan mendukung index negatif serta batas yang di-clamp. `split(text, "")` memecah string menjadi code point. grapheme cluster seperti emoji gabungan bisa dihitung sebagai lebih dari satu code point.

function expression membuat lambda yang menangkap closure. parameter default hanya boleh diletakkan di akhir signature; nilainya dievaluasi ketika argument tidak diberikan, dan dapat memakai parameter sebelumnya:

```geats
let offset = 10;
let add = function(value, amount = 1) {
    offset = offset + amount;
    return value + offset;
};

function greet(name, prefix = "halo ") {
    return prefix + name;
}

print(add(2), greet("geats"));
```

`return;` mengembalikan `null`. template string memakai backtick dan `${expression}`; expression penuh geats didukung. `+=` menambahkan angka atau menggabungkan string, sedangkan `-=` mengurangi angka:

```geats
let name = "geats";
let count = 1;
count += 2;
print(`halo ${name}, total ${count}`);
```

`+=` dan `-=` mendukung target variable, property, dan index yang sama seperti `=`. variadic parameter belum tersedia.

## array dan object

array dan object bisa dimutasi langsung, termasuk di dalam struktur bersarang:

```geats
let values = [1, 2];
values[0] = 10;

let person = { profile: { name: "rei" }, tags: ["geats"] };
person.profile.name = "hana";
person.tags[0] = "language";
person.active = true;
```

array hanya menerima index integer non-negatif yang sudah ada; index invalid menghasilkan error dan tidak memperpanjang array. object bisa ditambah atau diperbarui lewat property maupun index. mutation terlihat melalui semua alias ke object/array yang sama.

helper collection tersedia sebagai builtin global:

```geats
let items = [1, 2];
let alias = items;
push(items, 3);              // memutasi array; hasilnya panjang baru
let last = pop(alias);       // memutasi alias yang sama; array kosong menghasilkan null
let first = slice(items, 0, 1); // shallow copy; end eksklusif
let text = join(items, "-");  // separator opsional; default-nya koma

let person = { "name": "rei", "active": true };
let names = keys(person);       // key alfabetis
let entries = values(person);   // urutan nilai sesuai keys()
let hasName = hasKey(person, "name");
```

`contains(array, value)` membandingkan nilai secara mendalam. `slice` mendukung index negatif dari akhir dan men-clamp batas ke panjang array; jika end sebelum start, hasilnya array kosong.

array dan object juga dapat diiterasi langsung:

```geats
let values = [10, 20, 30];
for index, value in values {
    print(index, value);
}

let person = { "name": "rei", "active": true };
for key, value in person {
    print(key, value); // key diproses dalam urutan alfabetis
}
```

iterasi collection memakai snapshot dangkal yang dibuat sebelum loop dimulai. perubahan array/object di dalam loop tidak mengubah daftar elemen yang diiterasi.

## input/output inti

`input(prompt?)` membaca satu baris dari stdin tanpa perlu import. prompt opsional ditulis ke stdout tanpa newline. EOF mengembalikan `null`; baris terakhir tetap dikembalikan walau tidak diakhiri newline.

```geats
let name = input("nama: ");
if name != null {
    print("halo, " + name);
}
```

## error handling

`try` menangkap nilai yang dilempar dengan `throw` dan error runtime/library synchronous. nilai yang dilempar diterima apa adanya; error runtime/library tersedia sebagai object yang punya `type`, `message`, `code`, `file`, `line`, dan `column`.

```geats
try {
    let result = 10 / 0;
} catch (err) {
    print.err(err.code, err.message);
} finally {
    print("blok ini selalu dijalankan");
}

throw "custom error";
```

`finally` opsional, dan juga bisa dipakai tanpa `catch`. error syntax dan error dari callback HTTP asynchronous tidak bisa ditangkap oleh `try`; detail perilaku ada di [`SPEC.md`](SPEC.md).

## modules

module lokal dapat mengekspor variable/function, lalu nama yang dibutuhkan di-import secara eksplisit:

```geats
import { add as sum } from "./math.gts";

print(sum(2, 3));
```

```geats
// math.gts
export function add(a, b) {
    return a + b;
}
```

path import relatif terhadap file yang meng-import; ekstensi `.gts` boleh dihilangkan. module dijalankan sekali per program dan hasil export-nya di-cache. nama yang tidak di-export bersifat private. runtime menyediakan `ModuleResolver` agar strategi resolusi tambahan dapat dipasang tanpa mengubah parser maupun evaluator utama.

### package lokal

package lokal bisa langsung digunakan tanpa package manager dengan menaruhnya di `.geats_modules/<nama-package>/`. setiap package punya `manifest.yaml` yang menentukan `name` dan `entry`; `version` serta `description` boleh disertakan sebagai metadata.

```text
.geats_modules/
└── greeting/
    ├── manifest.yaml
    └── src/
        └── main.gts
```

```yaml
name: greeting
version: 0.1.0
description: fungsi sapaan
entry: src/main.gts
```

import menggunakan nama package yang sama dengan nama folder/field `name`. package entry mengekspor API dengan `export let` atau `export function`, seperti module lokal:

```geats
import { greet } from "greeting";
print(greet("geats"));
```

### dependency Git

dependency project ditulis di `modules.yaml`; tidak ada command package manager terpisah. saat script meng-import dependency yang terdaftar, geats mengunduh dependency dan dependency transitifnya, lalu menyimpan commit serta hash konten di `modules.lock.yaml`.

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

repo dependency harus punya `manifest.yaml` pada root repo atau `subdir` yang ditentukan. `name` di manifest harus sama dengan nama dependency dan `entry` harus menunjuk file `.gts`. dependency transitif dapat mendeklarasikan `modules.yaml` sendiri. import bare hanya bisa memakai dependency yang terdaftar; untuk package lokal yang tidak dideklarasikan, resolver tetap mencari `.geats_modules/<nama>/manifest.yaml`.

`modules.lock.yaml` mengunci commit dan SHA-256 package tree; simpan file ini bersama source project agar eksekusi berikutnya memakai versi yang sama. cache unduhan tersimpan di `.geats_modules/.cache/` dan diabaikan Git. ref branch/tag di `modules.yaml` memilih versi awal; setelah terkunci, commit dalam lockfile yang dipakai. nama dependency yang sama dengan sumber/ref/subdir berbeda menghasilkan error.

sumber Git mendukung HTTPS dan SSH. HTTPS URL tidak boleh menyertakan kredensial; untuk repository privat gunakan SSH agent (`SSH_AUTH_SOCK`) dan host key yang sudah ada di `known_hosts`. submodule Git dan symlink di dalam package tidak didukung. package dibatasi 100.000 file dan 128 MiB. dependency harus berupa repository Git dengan manifest YAML. file lama `module.yaml`, `module.lock.yaml`, dan `manifest.toml` ditolak; ubah namanya ke `modules.yaml`, `modules.lock.yaml`, dan `manifest.yaml`. registry khusus dan pencarian versi otomatis belum tersedia.

## standard library

`print(...)` tersedia langsung tanpa import. `print()` dan `print.out()` menulis ke stdout; `print.err()` menulis ke stderr. standard library lainnya perlu di-import sebelum dipakai, dan module dapat digabung di namespace `std`:

```geats
import std from "std:math";
import std from "std:HttpReq";
import std from "std:httpServer";

print("hasil:", std.math.sqrt(81));
let response = std.HttpReq("GET", "http://127.0.0.1:8080/");
```

module yang tersedia: `std:math`, `std:fs`, `std:path`, `std:json`, `std:mcp`, `std:string`, `std:url`, `std:xml`, `std:csv`, `std:yaml`, `std:zip`, `std:regex`, `std:uuid`, `std:base64`, `std:env`, `std:time`, `std:os`, `std:sqlite`, `std:mail`, `std:HttpReq`, `std:httpServer`, dan gabungan HTTP `std:http`. akses filesystem melalui `std.fs.*`, path melalui `std.path.*`, JSON melalui `std.json.*`, MCP/JSON-RPC melalui `std.mcp.*`, string melalui `std.string.*`, URL melalui `std.url.*`, XML/CSV/YAML/ZIP melalui module masing-masing, regex melalui `std.regex.*`, UUID melalui `std.uuid.generate`, Base64 melalui `std.base64.*`, environment melalui `std.env.get`, waktu melalui `std.time.now`, fitur proses/sistem melalui `std.os.*`, database SQLite melalui `std.sqlite.*`, dan pengiriman email melalui `std.mail.send()`.

`std.path.basename(path)` mengambil komponen terakhir dari path, misalnya untuk membuat usage CLI berdasarkan `__file`. `std.uuid.generate()` menghasilkan UUID v4 acak. `std.regex.match(text, pattern)` menghasilkan boolean; `std.regex.replace(text, pattern, replacement)` mengganti semua match menggunakan Go RE2. `std.base64.encode(text)` dan `decode(text)` memakai Base64 standar RFC 4648; input decode invalid menghasilkan error.

`std.url.parse(value)` memecah URL, `resolve(base, reference)` menyelesaikan relative URL, dan `queryEncode`/`queryDecode` menangani query parameters. `std.csv.parse` menghasilkan array rows; `parseObjects` memakai header pertama. API table baru (`parseTable`, `castTable`, `encodeTable`) mempertahankan urutan header dan mendukung konversi numerik eksplisit lewat `numberColumns`; tanpa schema, semua kolom CSV tetap string. `std.yaml.parseTable`/`encodeTable` mempertahankan urutan kolom pada sequence of mappings, sementara API `parse`/`encode` lama tetap tersedia. `std.xml.parse`/`encode` memakai tree node `{name, namespace, attributes, children}` dan text node `{text}`. `std.zip.create(path, entries)` membuat arsip dari file `{source, name}`; `extract(path, destination)` menolak path traversal dan symlink, serta membatasi hasil ekstrak ke 10.000 entry dan 100 MiB.

`std.json.decode(text)` mengubah string JSON menjadi nilai Geats, termasuk array/object bersarang. input invalid menghasilkan error yang berisi offset byte jika tersedia:

```geats
import std from "std:json";

let value = std.json.decode("{\"name\":\"rei\",\"scores\":[10,20]}");
print(value.name, value.scores[0]);
```

### MCP dan JSON-RPC

`std:mcp` menyediakan helper protokol untuk membangun backend MCP tanpa framework server otomatis. `std.mcp.parse(text)` mem-parse dan memvalidasi satu pesan JSON-RPC 2.0; `encode(message)` menserialisasi pesan yang valid. `request(id, method, params?)`, `notification(method, params?)`, `response(id, result)`, dan `error(id, code, message, data?)` membuat bentuk pesan standar.

`std.mcp.schema` membantu menyusun input schema JSON Schema lewat `string(options?)`, `number(options?)`, `integer(options?)`, `boolean(options?)`, `array(items, options?)`, `object(properties, required?, options?)`, dan `enum(values, options?)`. Options diteruskan sebagai keyword JSON Schema; tipe schema yang dibangun tidak bisa dioverride. `object` default menolak property tambahan.

`read()` membaca dan mem-parse satu pesan JSON-RPC per baris dari stdin; EOF mengembalikan `null`. `write(message)` memvalidasi lalu menulis satu pesan JSON-RPC per baris ke stdout. Keduanya mendukung transport stdio; untuk HTTP atau alur server khusus, gunakan `parse`/`encode` bersama `std:http`. Library ini menyediakan protocol building blocks, bukan registrasi tool, handshake, routing, atau server MCP otomatis. `protocolVersion` berisi versi MCP `2025-11-25`.

```geats
import std from "std:mcp";

let inputSchema = std.mcp.schema.object({
    "name": std.mcp.schema.string({"minLength": 1}),
    "count": std.mcp.schema.integer({"minimum": 1})
}, ["name"]);

let request = std.mcp.read();
if request != null {
    std.mcp.write(std.mcp.response(request.id, {"inputSchema": inputSchema}));
}
```

### database SQLite

`std.sqlite.open(path)` membuka atau membuat database SQLite. handle database menyediakan `exec`, `query`, `begin`, dan `close`. parameter query di-bind ke placeholder `?`; jangan menggabungkan input pengguna ke SQL.

```geats
import std from "std:sqlite";

let db = std.sqlite.open("app.sqlite");
db.exec("CREATE TABLE IF NOT EXISTS users (id INTEGER PRIMARY KEY, name TEXT)");
db.exec("INSERT INTO users (name) VALUES (?)", ["hana"]);
let users = db.query("SELECT id, name FROM users WHERE name = ?", ["hana"]);

let tx = db.begin();
tx.exec("INSERT INTO users (name) VALUES (?)", ["rei"]);
tx.commit();
db.close();
```

`exec` mengembalikan `lastInsertId` dan `rowsAffected`; `query` mengembalikan array object, satu object per row. handle transaction punya `exec`, `query`, `commit`, dan `rollback`. database dan transaksi yang belum ditutup dibersihkan runtime ketika program selesai; transaksi aktif di-rollback.

### proses dan sistem operasi

`std.os.run(program, args, options?)` menjalankan executable secara synchronous tanpa shell. `args` harus berupa array string; hasilnya object dengan `exitCode`, `stdout`, dan `stderr`. opsi yang tersedia adalah `cwd`. kegagalan menjalankan executable menghasilkan error, sedangkan exit code non-zero tetap dikembalikan di result.

```geats
import std from "std:os";

let result = std.os.run("program", ["--version"]);
print(result.exitCode, result.stdout, result.stderr);
std.os.args();
std.os.cwd();
std.os.platform;
std.os.arch;
```

`std.os.chdir(path)` mengubah working directory proses geats.
`exit(code)` menghentikan script dengan status integer `0` sampai `255`. `finally` tetap dijalankan dan resource runtime ditutup sebelum CLI mengembalikan status tersebut.

semua path relatif di `std.fs` dan `std.path` dihitung dari working directory proses saat operasi dilakukan; `std.os.chdir()` mengubah basis path relatif berikutnya. `std.fs.exists`, `isFile`, dan `isDir` mengembalikan `false` jika path tidak ada, tetapi meneruskan error filesystem lain.

### mengirim email

**status: eksperimental.** SMTP TLS, autentikasi, dan format pesan baru diuji dengan server SMTP lokal; pengiriman berhasil ke provider email sungguhan belum terverifikasi. implementasi masih mungkin memiliki cacat dan belum disarankan untuk produksi.

`std.mail.send(config)` mengirim email lewat SMTP dengan TLS wajib. port 587 (default) memakai STARTTLS; port 465 memakai TLS langsung. autentikasi SMTP opsional, tetapi `username` dan `password` harus dipasangkan. simpan kredensial di environment, bukan di source code.

```geats
import std from "std:mail";
import std from "std:env";

std.mail.send({
    "host": std.env.get("GEATS_SMTP_HOST"),
    "username": std.env.get("GEATS_SMTP_USERNAME"),
    "password": std.env.get("GEATS_SMTP_PASSWORD"),
    "from": "reports@example.com",
    "to": ["team@example.com"],
    "subject": "laporan harian",
    "text": "laporan terlampir",
    "attachments": [
        { "path": "reports/daily.pdf", "filename": "daily.pdf" }
    ]
});
```

`host`, `from`, `to`, `subject`, dan salah satu dari `text` atau `html` wajib diisi. `to` menerima satu alamat atau array alamat; kalau `text` dan `html` keduanya diberikan, keduanya dikirim sebagai alternatif. attachment memakai object `{path, filename?, contentType?}`; path relatif dihitung dari working directory proses. batas attachment adalah 20 file, 10 MiB per file, dan 20 MiB total. `timeoutMs` opsional, default 30000, rentang 1–300000. pemanggilan synchronous mengembalikan `null` saat berhasil dan error jika validasi, koneksi, TLS, autentikasi, atau pengiriman gagal.

### server HTTP lokal

`std.HttpServer(port, handler, host?)` memulai HTTP server secara asynchronous. host default-nya `127.0.0.1`; gunakan host lain secara eksplisit jika memang ingin menerima koneksi dari luar mesin. handler menerima object request (`method`, `path`, `rawQuery`, `query`, `headers`, `body`, `remoteAddr`) dan mengembalikan string atau response object. response object mendukung `status`, `headers`, dan `body`.

```geats
import std from "std:httpServer";

function home(request) {
    return {
        "status": 200,
        "headers": { "content-type": "text/plain" },
        "body": "halo dari " + request.path
    };
}

let server = std.HttpServer(8080, home);
print("server jalan di http://" + server.address);
```

server menyediakan `address`, `port`, dan `close()`. kalau script selesai saat server masih aktif, proses tetap berjalan sampai `SIGINT`/`SIGTERM`, lalu server ditutup dengan graceful shutdown. ukuran request body dibatasi 1 MiB.

HTTP client `std.HttpReq(method, url, body?, headers?, options?)` punya timeout default 60 detik dan batas response 16 MiB. options dapat mengatur `timeoutMs` (1–300000) dan `maxResponseBytes` (1–67108864). hasil `headers` tetap memberi nilai pertama untuk kompatibilitas; `headerValues` menyimpan semua nilai header sebagai array.
