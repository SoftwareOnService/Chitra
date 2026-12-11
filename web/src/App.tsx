import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  ArrowDownUp, FolderPlus, Grid2X2, ImageOff, List, Menu, RefreshCw, Search, Upload, X,
} from 'lucide-react'
import { AssetCard } from '@/components/asset-card'
import { AssetInspector } from '@/components/asset-inspector'
import { useAuth } from '@/components/auth-provider'
import { Brand } from '@/components/brand'
import { FolderCard } from '@/components/folder-card'
import { LibraryTable } from '@/components/library-table'
import { MoveAssetDialog } from '@/components/move-asset-dialog'
import { NewFolderDialog } from '@/components/new-folder-dialog'
import { UploadDialog } from '@/components/upload-dialog'
import { WorkspaceSidebar, type LibraryScope } from '@/components/workspace-sidebar'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import {
  Breadcrumb, BreadcrumbItem, BreadcrumbLink, BreadcrumbList, BreadcrumbPage, BreadcrumbSeparator,
} from '@/components/ui/breadcrumb'
import { Button } from '@/components/ui/button'
import {
  Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle,
} from '@/components/ui/empty'
import { InputGroup, InputGroupAddon, InputGroupInput, InputGroupText } from '@/components/ui/input-group'
import {
  Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue,
} from '@/components/ui/select'
import { Separator } from '@/components/ui/separator'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Toaster, toast } from '@/components/ui/toast'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { TooltipProvider } from '@/components/ui/tooltip'
import { ApiError, api, downloadOriginal, type Asset, type Folder, type FolderContents } from '@/lib/api'
import { displayName, initials } from '@/lib/auth'
import { runtimeEnv } from '@/lib/auth-config'
import { formatBytes } from '@/lib/format'

const ROOT_FOLDER_ID = runtimeEnv().VITE_ROOT_FOLDER_ID ?? '01ARZ3NDEKTSV4RRFFQ69G5FAV'
const EMPTY_CONTENTS: FolderContents = { folders: [], assets: [] }
const sortItems = [
  { label: 'Newest first', value: 'newest' },
  { label: 'Oldest first', value: 'oldest' },
  { label: 'Name A–Z', value: 'name' },
  { label: 'Largest first', value: 'size' },
]

type MediaFilter = 'ALL' | 'IMAGE' | 'VIDEO'
type ViewMode = 'grid' | 'list'
type SortMode = 'newest' | 'oldest' | 'name' | 'size'
interface TrailEntry { id: string; name: string }

function normalizeContents(contents: FolderContents): FolderContents {
  return { ...contents, folders: contents.folders ?? [], assets: contents.assets ?? [] }
}

export default function App() {
  const { user, oidc, signOut } = useAuth()
  const [currentFolderId, setCurrentFolderId] = useState(ROOT_FOLDER_ID)
  const [currentFolder, setCurrentFolder] = useState<Folder>()
  const [contents, setContents] = useState<FolderContents>(EMPTY_CONTENTS)
  const [trail, setTrail] = useState<TrailEntry[]>([{ id: ROOT_FOLDER_ID, name: 'All assets' }])
  const [knownFolders, setKnownFolders] = useState<Map<string, Folder>>(new Map())
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)
  const [error, setError] = useState('')
  const [connected, setConnected] = useState(false)
  const [query, setQuery] = useState('')
  const [mediaFilter, setMediaFilter] = useState<MediaFilter>('ALL')
  const [scope, setScope] = useState<LibraryScope>('ALL')
  const [sort, setSort] = useState<SortMode>('newest')
  const [view, setView] = useState<ViewMode>('grid')
  const [selectedAsset, setSelectedAsset] = useState<Asset | null>(null)
  const [moveAsset, setMoveAsset] = useState<Asset | null>(null)
  const [uploadOpen, setUploadOpen] = useState(false)
  const [folderOpen, setFolderOpen] = useState(false)
  const [mobileNavOpen, setMobileNavOpen] = useState(false)
  const searchRef = useRef<HTMLInputElement>(null)
  const requestRef = useRef(0)

  const rememberFolders = useCallback((folders: Folder[]) => {
    setKnownFolders((current) => {
      const next = new Map(current)
      folders.forEach((folder) => next.set(folder.id, folder))
      return next
    })
  }, [])

  const refreshContents = useCallback(async (quiet = true) => {
    if (!quiet) setRefreshing(true)
    try {
      const result = normalizeContents(await api.getContents(currentFolderId))
      setContents(result)
      rememberFolders(result.folders ?? [])
      setConnected(true)
      setError('')
      setSelectedAsset((selected) => selected
        ? result.assets?.find((asset) => asset.id === selected.id) ?? selected
        : null)
    } catch (reason) {
      if (!quiet) setError(reason instanceof Error ? reason.message : 'Could not refresh this folder.')
      if (reason instanceof ApiError && reason.status === 0) setConnected(false)
    } finally {
      if (!quiet) setRefreshing(false)
    }
  }, [currentFolderId, rememberFolders])

  useEffect(() => {
    const requestID = ++requestRef.current
    setLoading(true)
    setError('')
    Promise.all([api.getFolder(currentFolderId), api.getContents(currentFolderId)])
      .then(([folder, rawContents]) => {
        if (requestRef.current !== requestID) return
        const nextContents = normalizeContents(rawContents)
        setCurrentFolder(folder)
        setContents(nextContents)
        setConnected(true)
        rememberFolders([folder, ...(nextContents.folders ?? [])])
        setTrail((current) => current.map((entry) => entry.id === folder.id
          ? { ...entry, name: folder.id === ROOT_FOLDER_ID ? 'All assets' : folder.name }
          : entry))
      })
      .catch((reason) => {
        if (requestRef.current !== requestID) return
        setError(reason instanceof Error ? reason.message : 'Could not open this folder.')
        if (reason instanceof ApiError && reason.status === 0) setConnected(false)
      })
      .finally(() => {
        if (requestRef.current === requestID) setLoading(false)
      })
  }, [currentFolderId, rememberFolders])

  const hasActiveAssets = useMemo(
    () => contents.assets?.some((asset) => ['PENDING', 'PROCESSING'].includes(asset.status)) ?? false,
    [contents.assets],
  )

  useEffect(() => {
    if (!hasActiveAssets) return
    const timer = window.setInterval(() => void refreshContents(), 3500)
    return () => window.clearInterval(timer)
  }, [hasActiveAssets, refreshContents])

  useEffect(() => {
    function handleKeydown(event: KeyboardEvent) {
      const target = event.target as HTMLElement
      if (event.key === '/' && !['INPUT', 'TEXTAREA'].includes(target.tagName)) {
        event.preventDefault()
        searchRef.current?.focus()
      }
    }
    window.addEventListener('keydown', handleKeydown)
    return () => window.removeEventListener('keydown', handleKeydown)
  }, [])

  function resetView() {
    setQuery('')
    setMediaFilter('ALL')
    setScope('ALL')
    setSelectedAsset(null)
  }

  function openFolder(folder: Folder) {
    setTrail((current) => {
      const existing = current.findIndex((entry) => entry.id === folder.id)
      if (existing >= 0) return current.slice(0, existing + 1)
      return [...current, { id: folder.id, name: folder.name }]
    })
    setCurrentFolderId(folder.id)
    setMobileNavOpen(false)
    resetView()
  }

  function goRoot() {
    setTrail([{ id: ROOT_FOLDER_ID, name: 'All assets' }])
    setCurrentFolderId(ROOT_FOLDER_ID)
    setMobileNavOpen(false)
    resetView()
  }

  function goToTrail(index: number) {
    const destination = trail[index]
    if (!destination) return
    setTrail((current) => current.slice(0, index + 1))
    setCurrentFolderId(destination.id)
    resetView()
  }

  const allAssets = useMemo(() => contents.assets ?? [], [contents.assets])
  const allFolders = useMemo(() => contents.folders ?? [], [contents.folders])
  const activeCount = allAssets.filter((asset) => ['PENDING', 'PROCESSING'].includes(asset.status)).length
  const failedCount = allAssets.filter((asset) => asset.status === 'FAILED').length
  const totalBytes = allAssets.reduce((sum, asset) => sum + asset.size_bytes, 0)

  const filteredAssets = useMemo(() => {
    const normalizedQuery = query.trim().toLowerCase()
    const result = allAssets.filter((asset) => {
      if (normalizedQuery && !asset.filename.toLowerCase().includes(normalizedQuery)) return false
      if (mediaFilter !== 'ALL' && asset.media_type !== mediaFilter) return false
      if (scope === 'ACTIVE' && !['PENDING', 'PROCESSING'].includes(asset.status)) return false
      if (scope === 'FAILED' && asset.status !== 'FAILED') return false
      return true
    })
    return result.sort((a, b) => {
      if (sort === 'name') return a.filename.localeCompare(b.filename)
      if (sort === 'size') return b.size_bytes - a.size_bytes
      const direction = sort === 'oldest' ? 1 : -1
      return direction * (new Date(a.created_at).getTime() - new Date(b.created_at).getTime())
    })
  }, [allAssets, mediaFilter, query, scope, sort])

  const filteredFolders = useMemo(() => {
    if (scope !== 'ALL' || mediaFilter !== 'ALL') return []
    const normalizedQuery = query.trim().toLowerCase()
    return allFolders
      .filter((folder) => !normalizedQuery || folder.name.toLowerCase().includes(normalizedQuery))
      .sort((a, b) => a.name.localeCompare(b.name))
  }, [allFolders, mediaFilter, query, scope])

  const folderName = currentFolderId === ROOT_FOLDER_ID ? 'All assets' : currentFolder?.name ?? 'Folder'
  const title = scope === 'ACTIVE' ? 'In progress' : scope === 'FAILED' ? 'Needs attention' : folderName
  const itemCount = filteredAssets.length + filteredFolders.length
  const folderList = [...knownFolders.values()].sort((a, b) => a.name.localeCompare(b.name))

  async function handleDownload(asset: Asset) {
    try {
      await downloadOriginal(asset)
      toast.add({ title: 'Download started', description: asset.filename, type: 'success' })
    } catch (reason) {
      toast.add({
        title: 'Could not download the original',
        description: reason instanceof Error ? reason.message : 'Try again in a moment.',
        type: 'error',
      })
    }
  }

  async function copyAssetID(asset: Asset) {
    try {
      await navigator.clipboard.writeText(asset.id)
      toast.add({ title: 'Asset ID copied', type: 'success' })
    } catch {
      toast.add({ title: 'Could not access the clipboard', description: asset.id, type: 'error' })
    }
  }

  async function loadMore() {
    if (!contents.next_cursor) return
    setRefreshing(true)
    try {
      const next = normalizeContents(await api.getContents(currentFolderId, contents.next_cursor))
      setContents((current) => ({
        folders: [...(current.folders ?? []), ...(next.folders ?? [])],
        assets: [...(current.assets ?? []), ...(next.assets ?? [])],
        next_cursor: next.next_cursor,
      }))
      rememberFolders(next.folders ?? [])
    } catch (reason) {
      toast.add({ title: 'Could not load more assets', description: reason instanceof Error ? reason.message : undefined, type: 'error' })
    } finally {
      setRefreshing(false)
    }
  }

  const sidebar = (
    <WorkspaceSidebar
      folders={folderList}
      currentFolderId={currentFolderId}
      rootFolderId={ROOT_FOLDER_ID}
      scope={scope}
      activeCount={activeCount}
      failedCount={failedCount}
      totalBytes={totalBytes}
      connected={connected}
      userName={displayName(user)}
      userInitials={initials(user)}
      authModeLabel={oidc ? 'SSO' : 'Local'}
      onSignOut={oidc ? () => void signOut() : undefined}
      onNavigate={openFolder}
      onRoot={goRoot}
      onScope={(nextScope) => { setScope(nextScope); setMobileNavOpen(false) }}
      onUpload={() => { setUploadOpen(true); setMobileNavOpen(false) }}
      onNewFolder={() => { setFolderOpen(true); setMobileNavOpen(false) }}
    />
  )

  return (
    <TooltipProvider>
      <div className="min-h-svh bg-background">
        <aside className="fixed inset-y-0 left-0 hidden w-64 border-r lg:block">{sidebar}</aside>
        <Sheet open={mobileNavOpen} onOpenChange={setMobileNavOpen}>
          <SheetContent side="left" className="w-[280px] p-0 sm:max-w-[300px]">
            <SheetHeader className="sr-only"><SheetTitle>Workspace navigation</SheetTitle></SheetHeader>
            {sidebar}
          </SheetContent>
        </Sheet>

        <div className="min-h-svh lg:pl-64">
          <header className="sticky top-0 z-30 flex h-16 items-center gap-3 border-b bg-background/90 px-4 backdrop-blur-md md:px-8">
            <div className="flex items-center gap-2 lg:hidden">
              <Button variant="ghost" size="icon" aria-label="Open navigation" onClick={() => setMobileNavOpen(true)}>
                <Menu />
              </Button>
              <Brand compact />
            </div>
            <Breadcrumb className="hidden min-w-0 flex-1 md:block">
              <BreadcrumbList className="flex-nowrap overflow-hidden text-xs">
                {trail.map((entry, index) => (
                  <span key={entry.id} className="flex min-w-0 items-center gap-1.5">
                    {index > 0 && <BreadcrumbSeparator />}
                    <BreadcrumbItem className="min-w-0">
                      {index === trail.length - 1 ? (
                        <BreadcrumbPage className="truncate">{entry.name}</BreadcrumbPage>
                      ) : (
                        <BreadcrumbLink
                          render={<button type="button" className="max-w-40 cursor-pointer truncate" />}
                          onClick={() => goToTrail(index)}
                        >
                          {entry.name}
                        </BreadcrumbLink>
                      )}
                    </BreadcrumbItem>
                  </span>
                ))}
              </BreadcrumbList>
            </Breadcrumb>
            <div className="ml-auto flex items-center gap-2">
              <InputGroup className="hidden h-9 w-64 bg-card md:flex xl:w-80">
                <InputGroupInput
                  ref={searchRef}
                  value={query}
                  onChange={(event) => setQuery(event.target.value)}
                  placeholder="Search this folder"
                  aria-label="Search this folder"
                />
                <InputGroupAddon><Search /></InputGroupAddon>
                {query ? (
                  <InputGroupAddon align="inline-end">
                    <button type="button" className="cursor-pointer" aria-label="Clear search" onClick={() => setQuery('')}><X /></button>
                  </InputGroupAddon>
                ) : (
                  <InputGroupAddon align="inline-end"><InputGroupText>/</InputGroupText></InputGroupAddon>
                )}
              </InputGroup>
              <Button variant="ghost" size="icon" aria-label="Refresh folder" onClick={() => void refreshContents(false)} disabled={refreshing}>
                <RefreshCw className={refreshing ? 'animate-spin' : undefined} />
              </Button>
            </div>
          </header>

          <main className="mx-auto flex w-full max-w-[1600px] flex-col gap-7 px-4 py-7 md:px-8 md:py-9">
            <section className="library-enter flex flex-col gap-5 md:flex-row md:items-end md:justify-between">
              <div className="flex flex-col gap-2">
                <p className="text-sm text-muted-foreground">Atelier Studio / {folderName}</p>
                <h1 className="font-heading text-4xl font-medium tracking-[-0.045em] text-balance md:text-[2.65rem]">{title}</h1>
                <p className="max-w-xl text-sm leading-relaxed text-muted-foreground">
                  {scope === 'ALL' ? 'Browse original files and the previews made for your team.' : scope === 'ACTIVE' ? 'Uploads and previews currently being prepared.' : 'Assets that need a closer look before they are ready to use.'}
                </p>
              </div>
              <div className="flex flex-wrap gap-2">
                <Button variant="outline" onClick={() => setFolderOpen(true)}>
                  <FolderPlus data-icon="inline-start" />New folder
                </Button>
                <Button onClick={() => setUploadOpen(true)}>
                  <Upload data-icon="inline-start" />Upload assets
                </Button>
              </div>
            </section>

            <div className="md:hidden">
              <InputGroup className="h-10 bg-card">
                <InputGroupInput ref={searchRef} value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search this folder" aria-label="Search this folder" />
                <InputGroupAddon><Search /></InputGroupAddon>
              </InputGroup>
            </div>

            <section className="flex flex-wrap items-center gap-x-5 gap-y-2 text-sm text-muted-foreground" aria-label="Folder summary">
              <span><strong className="font-medium text-foreground">{allAssets.length + allFolders.length}</strong> items in this folder</span>
              <span className="size-1 rounded-full bg-border" />
              <span>{formatBytes(totalBytes)} of originals</span>
              {activeCount > 0 && <><span className="size-1 rounded-full bg-border" /><span>{activeCount} processing</span></>}
            </section>

            <Separator />

            <section className="flex flex-col gap-4 xl:flex-row xl:items-center xl:justify-between">
              <Tabs value={mediaFilter} onValueChange={(value) => setMediaFilter(value as MediaFilter)}>
                <TabsList variant="line" className="h-9">
                  <TabsTrigger value="ALL" className="px-3">All files</TabsTrigger>
                  <TabsTrigger value="IMAGE" className="px-3">Images</TabsTrigger>
                  <TabsTrigger value="VIDEO" className="px-3">Videos</TabsTrigger>
                </TabsList>
              </Tabs>
              <div className="flex flex-wrap items-center gap-2">
                <Select items={sortItems} value={sort} onValueChange={(value) => setSort(value as SortMode)}>
                  <SelectTrigger className="h-9 w-40 bg-card" aria-label="Sort assets">
                    <ArrowDownUp className="text-muted-foreground" />
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectGroup>{sortItems.map((item) => <SelectItem key={item.value} value={item.value}>{item.label}</SelectItem>)}</SelectGroup>
                  </SelectContent>
                </Select>
                <ToggleGroup
                  value={[view]}
                  onValueChange={(value) => { if (value[0]) setView(value[0] as ViewMode) }}
                  variant="outline"
                  spacing={0}
                  className="h-9"
                  aria-label="Library layout"
                >
                  <ToggleGroupItem value="grid" size="sm" className="size-9" aria-label="Grid view"><Grid2X2 /></ToggleGroupItem>
                  <ToggleGroupItem value="list" size="sm" className="size-9" aria-label="List view"><List /></ToggleGroupItem>
                </ToggleGroup>
              </div>
            </section>

            {error && (
              <Alert variant="destructive">
                <ImageOff />
                <AlertTitle>Could not load the library</AlertTitle>
                <AlertDescription>{error}</AlertDescription>
                <Button className="mt-2 w-fit" variant="outline" size="sm" onClick={() => void refreshContents(false)}>
                  Try again
                </Button>
              </Alert>
            )}

            {loading ? (
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
                {Array.from({ length: 8 }, (_, index) => (
                  <div key={index} className="flex flex-col gap-3 rounded-[14px] border bg-card p-0 pb-4">
                    <Skeleton className="aspect-[4/3] w-full rounded-b-none" />
                    <div className="flex flex-col gap-2 px-3.5"><Skeleton className="h-4 w-3/4" /><Skeleton className="h-3 w-1/3" /></div>
                  </div>
                ))}
              </div>
            ) : itemCount === 0 && !error ? (
              <Empty className="min-h-[380px] border bg-card/40">
                <EmptyHeader>
                  <EmptyMedia className="mb-3">
                    <div className="relative flex size-20 items-center justify-center">
                      <span className="absolute size-14 -rotate-6 rounded-xl border bg-secondary" />
                      <span className="absolute flex size-14 rotate-3 items-center justify-center rounded-xl bg-primary text-primary-foreground shadow-lg">
                        {query || scope !== 'ALL' || mediaFilter !== 'ALL' ? <Search className="size-6" /> : <Upload className="size-6" />}
                      </span>
                    </div>
                  </EmptyMedia>
                  <EmptyTitle className="font-heading text-2xl tracking-tight">
                    {query || scope !== 'ALL' || mediaFilter !== 'ALL' ? 'No matching assets' : 'This folder is ready for its first files'}
                  </EmptyTitle>
                  <EmptyDescription className="max-w-md">
                    {query || scope !== 'ALL' || mediaFilter !== 'ALL'
                      ? 'Try a different search or clear the current filters.'
                      : 'Upload photos and videos here. Chitra will keep the originals safe and prepare previews automatically.'}
                  </EmptyDescription>
                </EmptyHeader>
                <EmptyContent>
                  {query || scope !== 'ALL' || mediaFilter !== 'ALL' ? (
                    <Button variant="outline" onClick={resetView}>Clear filters</Button>
                  ) : (
                    <Button onClick={() => setUploadOpen(true)}><Upload data-icon="inline-start" />Upload assets</Button>
                  )}
                </EmptyContent>
              </Empty>
            ) : view === 'grid' ? (
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
                {filteredFolders.map((folder) => <FolderCard key={folder.id} folder={folder} onOpen={openFolder} />)}
                {filteredAssets.map((asset) => (
                  <AssetCard key={asset.id} asset={asset} onOpen={setSelectedAsset} onDownload={handleDownload} onMove={setMoveAsset} onCopyID={copyAssetID} />
                ))}
              </div>
            ) : (
              <LibraryTable folders={filteredFolders} assets={filteredAssets} onOpenFolder={openFolder} onOpenAsset={setSelectedAsset} onDownload={handleDownload} onMove={setMoveAsset} />
            )}

            {contents.next_cursor && !loading && (
              <div className="flex justify-center"><Button variant="outline" onClick={() => void loadMore()} disabled={refreshing}>Load more</Button></div>
            )}
          </main>
        </div>

        <NewFolderDialog
          open={folderOpen}
          onOpenChange={setFolderOpen}
          parentId={currentFolderId}
          parentName={folderName}
          onCreated={(folder) => {
            rememberFolders([folder])
            void refreshContents()
            toast.add({ title: 'Folder created', description: folder.name, type: 'success' })
          }}
        />
        <UploadDialog
          open={uploadOpen}
          onOpenChange={setUploadOpen}
          folderId={currentFolderId}
          folderName={folderName}
          onUploaded={() => {
            void refreshContents()
            toast.add({ title: 'Upload complete', description: 'Previews will appear as processing finishes.', type: 'success' })
          }}
        />
        <AssetInspector
          asset={selectedAsset}
          folderName={folderName}
          onOpenChange={(open) => !open && setSelectedAsset(null)}
          onDownload={handleDownload}
          onMove={(asset) => { setSelectedAsset(null); setMoveAsset(asset) }}
          onCopyID={copyAssetID}
        />
        <MoveAssetDialog
          asset={moveAsset}
          folders={folderList}
          onOpenChange={(open) => !open && setMoveAsset(null)}
          onMoved={() => {
            void refreshContents()
            toast.add({ title: 'Asset moved', description: 'Authorization is synchronizing with the destination folder.', type: 'success' })
          }}
        />
      </div>
      <Toaster />
    </TooltipProvider>
  )
}
