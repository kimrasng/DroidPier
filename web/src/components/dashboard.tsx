import { useEffect, useId, useState } from "react"
import { ChevronRight, ChevronsUpDown, KeyRound, Laptop, LogOut, RefreshCw, Smartphone, UserRound, Users, type LucideIcon } from "lucide-react"
import { Avatar, AvatarFallback } from "@/components/ui/avatar"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Separator } from "@/components/ui/separator"
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarRail,
  SidebarTrigger,
  useSidebar,
} from "@/components/ui/sidebar"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { ThemeRadio } from "@/components/theme"
import { Toaster, toast } from "@/components/toast"
import { AccountPanel, UsersPanel, WelcomePanel } from "@/components/accounts"
import { DevicesPanel } from "@/components/devices"
import { Logo, PostForm, initials } from "@/components/shared"
import type { Account, DashboardPage } from "@/page"

export type View = "devices" | "users" | "account" | "welcome"

const storageKey = "droidpier:view"

function isView(value: string, admin: boolean): value is View {
  return value === "devices" || value === "account" || value === "welcome" || (admin && value === "users")
}

function useView(admin: boolean) {
  const read = (): View => {
    const hash = window.location.hash.slice(1)
    if (isView(hash, admin)) return hash
    const saved = window.sessionStorage.getItem(storageKey) ?? ""
    return isView(saved, admin) ? saved : "devices"
  }
  const [view, setView] = useState<View>(read)
  useEffect(() => {
    if (window.location.pathname !== "/" || !window.location.hash) {
      window.history.replaceState(null, "", `/#${view}`)
    }
    const update = () => {
      setView(read())
      window.scrollTo(0, 0)
    }
    window.addEventListener("hashchange", update)
    return () => window.removeEventListener("hashchange", update)
  }, [])
  useEffect(() => {
    window.sessionStorage.setItem(storageKey, view)
  }, [view])
  return view
}

const labels: Record<View, string> = { devices: "기기", users: "사용자", account: "내 계정", welcome: "노트북 연결" }

type NavItem = { id: View; icon: LucideIcon; admin?: boolean }

const groups: { label: string; items: NavItem[] }[] = [
  { label: "관리", items: [{ id: "devices", icon: Smartphone }, { id: "users", icon: Users, admin: true }] },
  { label: "계정", items: [{ id: "welcome", icon: Laptop }, { id: "account", icon: KeyRound }] },
]

function UserMenu({ viewer, csrf }: { viewer: Account; csrf: string }) {
  const { isMobile } = useSidebar()
  const logoutForm = useId()
  return (
    <>
      <PostForm id={logoutForm} action="/logout" csrf={csrf}>{null}</PostForm>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <SidebarMenuButton size="lg" className="data-[state=open]:bg-sidebar-accent">
            <Avatar className="size-8 rounded-lg border">
              <AvatarFallback className="rounded-lg text-xs font-semibold">{initials(viewer.DisplayName)}</AvatarFallback>
            </Avatar>
            <span className="grid min-w-0 flex-1 text-left text-sm leading-tight">
              <span className="truncate font-medium">{viewer.DisplayName}</span>
              <span className="truncate text-xs text-muted-foreground">@{viewer.Username} · {viewer.Admin ? "관리자" : "멤버"}</span>
            </span>
            <ChevronsUpDown className="ml-auto size-4 text-muted-foreground" aria-hidden="true" />
          </SidebarMenuButton>
        </DropdownMenuTrigger>
        <DropdownMenuContent className="w-(--radix-dropdown-menu-trigger-width) min-w-56 rounded-lg" side={isMobile ? "top" : "right"} align="end" sideOffset={6}>
          <DropdownMenuLabel className="font-normal">
            <span className="block truncate text-sm font-medium">{viewer.DisplayName}</span>
            <span className="block truncate text-xs text-muted-foreground">{viewer.Email || `@${viewer.Username}`}</span>
          </DropdownMenuLabel>
          <DropdownMenuSeparator />
          <DropdownMenuItem asChild>
            <a href="#account"><UserRound aria-hidden="true" /> 내 계정</a>
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuLabel className="text-xs font-normal text-muted-foreground">테마</DropdownMenuLabel>
          <ThemeRadio />
          <DropdownMenuSeparator />
          <DropdownMenuItem onSelect={() => (document.getElementById(logoutForm) as HTMLFormElement | null)?.requestSubmit()}>
            <LogOut aria-hidden="true" /> 로그아웃
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </>
  )
}

function AppSidebar({ viewer, view, csrf }: { viewer: Account; view: View; csrf: string }) {
  const { setOpenMobile } = useSidebar()
  return (
    <Sidebar collapsible="icon" variant="floating">
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton size="lg" asChild tooltip="DroidPier">
              <a href="#devices">
                <Logo className="size-8" />
                <span className="grid min-w-0 flex-1 text-left leading-tight">
                  <span className="truncate text-sm font-semibold">DroidPier</span>
                  <span className="truncate text-xs text-muted-foreground">원격 Android 콘솔</span>
                </span>
              </a>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
      <SidebarContent>
        {groups.map((group) => {
          const items = group.items.filter((item) => viewer.Admin || !item.admin)
          return (
            <SidebarGroup key={group.label}>
              <SidebarGroupLabel>{group.label}</SidebarGroupLabel>
              <SidebarGroupContent>
                <SidebarMenu>
                  {items.map((item) => (
                    <SidebarMenuItem key={item.id}>
                      <SidebarMenuButton asChild isActive={view === item.id} tooltip={labels[item.id]}>
                        <a href={`#${item.id}`} aria-current={view === item.id ? "page" : undefined} onClick={() => setOpenMobile(false)}>
                          <item.icon aria-hidden="true" />
                          <span>{labels[item.id]}</span>
                          {item.id === "welcome" && !viewer.HasKey && (
                            <span className="ml-auto size-2 shrink-0 rounded-full bg-amber-500 group-data-[collapsible=icon]:hidden" role="img" aria-label="노트북 미연결" />
                          )}
                        </a>
                      </SidebarMenuButton>
                    </SidebarMenuItem>
                  ))}
                </SidebarMenu>
              </SidebarGroupContent>
            </SidebarGroup>
          )
        })}
      </SidebarContent>
      <SidebarFooter>
        <SidebarMenu>
          <SidebarMenuItem>
            <UserMenu viewer={viewer} csrf={csrf} />
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  )
}

export function Dashboard({ page }: { page: DashboardPage }) {
  const viewer = page.Viewer
  const view = useView(viewer.Admin)
  const [loadedView] = useState(view)
  useEffect(() => {
    document.title = `${labels[view]} · DroidPier`
  }, [view])
  useEffect(() => {
    // The server passes one-shot notices through the session after redirects.
    if (page.Notice) toast(page.Notice)
    if (page.Error) toast(page.Error, "error")
  }, [])
  const fresh = view === loadedView
  return (
    <SidebarProvider>
      <a href="#main" className="sr-only rounded-md bg-background px-4 py-2 focus:not-sr-only focus:absolute focus:top-2 focus:left-2 focus:z-50">
        본문으로 이동
      </a>
      <AppSidebar viewer={viewer} view={view} csrf={page.CSRF} />
      <SidebarInset className="min-w-0">
        <header className="flex h-14 shrink-0 items-center gap-2 px-4">
          <SidebarTrigger className="-ml-1" />
          <Separator orientation="vertical" className="mr-1 data-[orientation=vertical]:h-4" />
          <nav aria-label="현재 위치" className="min-w-0">
            <ol className="flex items-center gap-1.5 text-sm">
              <li className="hidden text-muted-foreground sm:block"><a href="#devices" className="hover:text-foreground">DroidPier</a></li>
              <li className="hidden text-muted-foreground sm:block" aria-hidden="true"><ChevronRight className="size-3.5" /></li>
              <li className="truncate font-medium" aria-current="page">{labels[view]}</li>
            </ol>
          </nav>
          <Tooltip>
            <TooltipTrigger asChild>
              <Button asChild variant="ghost" size="icon" className="ml-auto size-8">
                <a href="/" aria-label="새로고침"><RefreshCw aria-hidden="true" /></a>
              </Button>
            </TooltipTrigger>
            <TooltipContent>새로고침</TooltipContent>
          </Tooltip>
        </header>
        <main id="main" className="mx-auto grid w-full max-w-7xl grid-cols-1 gap-4 p-2 pt-0 sm:p-4 sm:pt-0">
          {view === "devices" && <DevicesPanel page={page} />}
          {view === "users" && <UsersPanel page={page} fresh={fresh} />}
          {view === "account" && <AccountPanel page={page} />}
          {view === "welcome" && <WelcomePanel page={page} />}
        </main>
      </SidebarInset>
      <Toaster />
    </SidebarProvider>
  )
}
