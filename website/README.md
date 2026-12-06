# geats website

static documentation and download site built with Astro for Vercel.

## local development

```sh
npm ci
npm run dev
npm run build
npm run preview
```

## deploy to vercel

import this repository into Vercel and set:

- project name: `geats-lang` (if available, the default domain becomes `geats-lang.vercel.app`)
- root directory: `website`
- framework preset: `Astro`
- build command: `npm run build`
- output directory: `dist`
- install command: `npm ci`

the static `install.sh` is served from `/install.sh`. downloads point to the latest GitHub Release for `reyhanaarch64/geats-lang`.

the same settings can be used with the Vercel CLI after authenticating in your own shell:

```sh
npx vercel --prod --name geats-lang
```

## binary releases

push a `v*` tag to run `.github/workflows/release.yml`. the workflow builds Linux, macOS, and Windows binaries for the supported architectures, publishes archives and a SHA-256 manifest, and creates or updates the matching GitHub Release.
