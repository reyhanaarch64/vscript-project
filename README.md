# geats

geats adalah bahasa scripting general-purpose yang ringan, ditulis dengan go. geats punya variable, function, array, object, conditional, loop, serta standard library untuk math, filesystem, json, environment variable, dan http request.

## build

butuh go 1.23 atau lebih baru.

```sh
./build.sh
```

binary dibuat di `dist/geats`. geats tidak membutuhkan ffmpeg, freetype, clang, atau dependency native.

## jalankan program

```sh
./dist/geats examples/hello.gts
```

atau langsung dengan go:

```sh
go run ./cmd/geats examples/hello.gts
```

file source geats menggunakan ekstensi `.gts`.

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

contoh lainnya tersedia di direktori [`examples`](examples).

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

path import relatif terhadap file yang meng-import; ekstensi `.gts` boleh dihilangkan. module dijalankan sekali per program dan hasil export-nya di-cache. nama yang tidak di-export bersifat private. import non-relative seperti nama package belum didukung; package manager/registry direncanakan terpisah. runtime menyediakan `ModuleResolver` agar kelak strategi resolusi package dapat ditambahkan tanpa mengubah syntax atau evaluator utama.

## built-in

- math: `abs`, `ceil`, `floor`, `sqrt`, `sin`, `cos`, `tan`, `min`, `max`, `clamp`, `lerp`
- data: `json(value)`
- filesystem: `readFile`, `writeFile`, `exists`, `isFile`, `isDir`, `fileSize`, `mkdir`, `remove`, `copyFile`, `moveFile`, `listDir`, `pathJoin`
- system: `env`, `now`
- http: `HttpReq(method, url, body?, headers?)`
- output: `print()` dan `print.out()` ke stdout; `print.err()` ke stderr
