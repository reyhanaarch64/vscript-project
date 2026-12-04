# changelog

## 0.1.0

- memperkenalkan geats sebagai bahasa scripting general-purpose
- menggunakan ekstensi source `.gts`
- menghapus renderer, audio/video, font, timeline, dan dependency multimedia
- menambahkan module lokal dengan named import/export, cache per eksekusi, dan deteksi cyclic import
- memisahkan resolusi module melalui `ModuleResolver` agar strategi package dapat ditambahkan kemudian
- mewajibkan import eksplisit untuk standard library melalui namespace `std`
- menambahkan standard HTTP client/server dan memisahkan standard library per tanggung jawab
- menambahkan `std:os` untuk eksekusi proses tanpa shell dan informasi proses/platform
- membangun CLI tanpa CGO atau library native
