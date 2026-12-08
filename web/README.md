# Chitra web

React frontend for the Chitra digital asset library.

## Stack

- Vite + React 19 + TypeScript
- Tailwind CSS v4
- shadcn/ui components built on Base UI
- Instrument Sans + Bricolage Grotesque, self-hosted through Fontsource

## Run locally

Start the Chitra API, authorization sync, and media workers using the repository README, then:

```sh
cd web
npm install
npm run dev
```

Open http://localhost:5173. Vite proxies `/api` to `http://localhost:8080`.

Copy `.env.example` to `.env.local` to change the local identity, root folder, or API URL. Development identity headers are intended only for the backend's `local`/`development` mode.

## Features

- Folder navigation with breadcrumbs and persistent known-folder shortcuts
- Folder creation
- Direct-to-S3 single and multipart uploads with per-file progress and retry
- Image and video previews using short-lived signed URLs
- Automatic polling while assets are queued or processing
- Asset inspector, original downloads, and moves
- Current-folder search, media filters, status filters, sorting, and pagination
- Responsive grid/list layouts and mobile navigation
- Loading, empty, error, and authorization-sync retry states

Search and filters operate on the currently open folder. The current backend does not expose a cross-folder search index yet.

## Verify

```sh
npm run test
npm run lint
npm run build
```
