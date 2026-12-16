import { useEffect, useState } from "react"
import { Cable, KeyRound, LogOut, RefreshCw, Smartphone, Users, type LucideIcon } from "lucide-react"
import { Avatar, AvatarFallback } from "@/components/ui/avatar"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Separator } from "@/components/ui/separator"
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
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
import { ThemeToggle } from "@/components/theme"
import { AddUserDialog, InstallCommand, MyAccount, UsersTable } from "@/components/accounts"
import { AddDeviceDialog, DeviceCard, DeviceTable, DevicesEmpty } from "@/components/devices"
import { Message, PageHeader, PostForm } from "@/components/shared"
import type { Account, DashboardPage } from "@/page"

type View = "devices" | "users" | "account"

const storageKey = "droidpier:view"

function isView(value: string, admin: boolean): value is View {
  return value === "devices" || value === "account" || (admin && value === "users")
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

const labels: Record<View, string> = { devices: "기기", users: "사용자", account: "내 계정" }

function AppSidebar({ viewer, view, csrf }: { viewer: Account; view: View; csrf: string }) {
  const { setOpenMobile } = useSidebar()
  const items: { id: View; icon: LucideIcon; admin: boolean }[] = [
    { id: "devices", icon: Smartphone, admin: false },
    { id: "users", icon: Users, admin: true },
    { id: "account", icon: KeyRound, admin: false },
  ]
  return (
    <Sidebar>
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton size="lg" asChild>
              <a href="/" className="font-semibold">
                <span className="grid size-8 place-items-center rounded-lg bg-primary text-primary-foreground">
                  <Cable className="size-4" aria-hidden="true" />
                </span>
                DroidPier
              </a>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
      <SidebarContent>
        <SidebarGroup>
          <SidebarGroupContent>
            <SidebarMenu aria-label="메뉴">
              {items.filter((item) => viewer.Admin || !item.admin).map((item) => (
                <SidebarMenuItem key={item.id}>
                  <SidebarMenuButton asChild isActive={view === item.id}>
                    <a href={`#${item.id}`} aria-current={view === item.id ? "page" : undefined} onClick={() => setOpenMobile(false)}>
                      <item.icon aria-hidden="true" />
                      <span>{labels[item.id]}</span>
                      {item.id === "account" && !viewer.HasKey && (
                        <span className="ml-auto size-2 rounded-full bg-destructive" role="img" aria-label="노트북 미연결" />
                      )}
                    </a>
                  </SidebarMenuButton>
                </SidebarMenuItem>
              ))}
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      </SidebarContent>
      <SidebarFooter>
        <div className="flex items-center gap-2 px-2 py-1.5">
          <Avatar className="size-8 rounded-lg">
            <AvatarFallback className="rounded-lg">{viewer.DisplayName.slice(0, 1).toUpperCase()}</AvatarFallback>
          </Avatar>
          <div className="grid min-w-0 flex-1 text-sm leading-tight">
            <span className="truncate font-medium">{viewer.DisplayName}</span>
            <span className="truncate text-xs text-muted-foreground">@{viewer.Username}</span>
          </div>
          <Badge variant="secondary">{viewer.Admin ? "관리자" : "멤버"}</Badge>
        </div>
        <PostForm action="/logout" csrf={csrf}>
          <SidebarMenuButton type="submit">
            <LogOut aria-hidden="true" /> 로그아웃
          </SidebarMenuButton>
        </PostForm>
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  )
}

function Notices({ page, view, loadedView }: { page: DashboardPage; view: View; loadedView: View }) {
  const fresh = view === loadedView
  return (
    <div className="grid gap-3 empty:hidden">
      {fresh && page.Notice && <Message kind="success">{page.Notice}</Message>}
      {fresh && page.Error && <Message kind="error">{page.Error}</Message>}
      {view === "devices" && page.HostError && <Message kind="info" title="AVD를 사용할 수 없습니다">{page.HostError}</Message>}
      {view === "devices" && page.JobBusy && (
        <Message kind="info" title="AVD를 만드는 중입니다">SDK를 내려받느라 몇 분 걸릴 수 있습니다. 새로고침하면 진행 상황을 확인할 수 있습니다.</Message>
      )}
      {view === "devices" && !page.Viewer.HasKey && (
        <Message
          kind="info"
          title="노트북을 연결하세요"
          action={<Button asChild size="sm" variant="outline"><a href="#account">내 계정에서 설치 명령 만들기</a></Button>}
        >
          설치 명령 한 줄로 개발 PC에 remote-android를 설치하고 ADB 공개 키를 등록합니다.
        </Message>
      )}
    </div>
  )
}

function useDesktop() {
  const query = "(min-width: 1024px)"
  const [desktop, setDesktop] = useState(() => window.matchMedia(query).matches)
  useEffect(() => {
    const media = window.matchMedia(query)
    const update = () => setDesktop(media.matches)
    media.addEventListener("change", update)
    return () => media.removeEventListener("change", update)
  }, [])
  return desktop
}

function DevicesView({ page, loadedView }: { page: DashboardPage; loadedView: View }) {
  const viewer = page.Viewer
  const devices = page.Devices ?? []
  const users = page.Users ?? []
  const desktop = useDesktop()
  const add = (
    <AddDeviceDialog csrf={page.CSRF} users={users} busy={page.JobBusy} avdUnavailable={!!page.HostError} />
  )
  return (
    <>
      <PageHeader
        title="기기"
        description={viewer.Admin ? "등록된 기기와 연결 상태를 확인하고 사용자에게 할당합니다." : "내게 할당된 기기와 연결 방법입니다."}
        action={viewer.Admin ? add : undefined}
      />
      <Notices page={page} view="devices" loadedView={loadedView} />
      {devices.length > 0 ? (
        desktop ? (
          <DeviceTable devices={devices} users={users} csrf={page.CSRF} admin={viewer.Admin} />
        ) : (
          <div className="grid items-start gap-4 sm:grid-cols-2">
            {devices.map((device) => (
              <DeviceCard key={`${device.Kind}:${device.Name}`} device={device} users={users} csrf={page.CSRF} admin={viewer.Admin} />
            ))}
          </div>
        )
      ) : (
        <DevicesEmpty admin={viewer.Admin} action={add} />
      )}
      {viewer.Admin && devices.length > 0 && (
        <p className="text-xs text-muted-foreground">
          {page.Forwarding
            ? "설치 명령으로 연결한 노트북은 할당된 기기로만 SSH 전달이 허용되고, 할당을 바꾸면 바로 반영됩니다. 서버의 기존 SSH 계정 권한은 바뀌지 않습니다."
            : "웹에서 할당해도 SSH·ADB 접근 권한은 바뀌지 않습니다. 화면에 표시되는 기기만 달라집니다."}
        </p>
      )}
    </>
  )
}

export function Dashboard({ page }: { page: DashboardPage }) {
  const viewer = page.Viewer
  const view = useView(viewer.Admin)
  const [loadedView] = useState(view)
  const members = (page.Users ?? []).filter((user) => user.Username !== viewer.Username)
  useEffect(() => {
    document.title = `${labels[view]} · DroidPier`
  }, [view])
  return (
    <SidebarProvider>
      <a href="#main" className="sr-only rounded-md bg-background px-4 py-2 focus:not-sr-only focus:absolute focus:top-2 focus:left-2 focus:z-50">
        본문으로 이동
      </a>
      <AppSidebar viewer={viewer} view={view} csrf={page.CSRF} />
      <SidebarInset className="min-w-0">
        <header className="sticky top-0 z-10 flex h-14 shrink-0 items-center gap-2 border-b bg-background px-4">
          <SidebarTrigger className="-ml-1" />
          <Separator orientation="vertical" className="mr-2 data-[orientation=vertical]:h-4" />
          <span className="text-sm text-muted-foreground">{labels[view]}</span>
          <Button asChild variant="ghost" size="sm" className="ml-auto">
            <a href="/"><RefreshCw aria-hidden="true" /> 새로고침</a>
          </Button>
          <ThemeToggle />
        </header>
        <main id="main" className="mx-auto grid w-full max-w-7xl gap-6 p-4 md:p-6 lg:px-8 lg:py-8">
          {view === "devices" && <DevicesView page={page} loadedView={loadedView} />}
          {view === "users" && (
            <>
              <PageHeader
                title="사용자"
                description="멤버 계정, ADB 공개 키와 연결된 노트북을 관리합니다."
                action={<AddUserDialog csrf={page.CSRF} />}
              />
              <Notices page={page} view="users" loadedView={loadedView} />
              {view === loadedView && page.Install && page.Install.Username !== viewer.Username && (
                <Message kind="info" title={`@${page.Install.Username}의 노트북 설치 명령`}>
                  <div className="mt-1 grid gap-2">
                    <p>사용자에게 직접 전달하세요. 다른 사람이 먼저 실행하면 그 PC가 이 계정으로 연결됩니다.</p>
                    <InstallCommand install={page.Install} />
                  </div>
                </Message>
              )}
              <UsersTable
                users={members}
                csrf={page.CSRF}
                action={<AddUserDialog csrf={page.CSRF} />}
                laptops={page.Laptops ?? []}
                installHelp={page.InstallHelp}
              />
            </>
          )}
          {view === "account" && (
            <>
              <PageHeader title="내 계정" description={`${viewer.DisplayName} · @${viewer.Username}`} />
              <Notices page={page} view="account" loadedView={loadedView} />
              <MyAccount page={page} />
            </>
          )}
          <footer className="flex flex-wrap items-center justify-end gap-x-3 pt-6 text-xs text-muted-foreground">
            <a className="hover:underline" href="/static/shadcn-LICENSE.txt">shadcn/ui</a>
            <a className="hover:underline" href="/static/inter-OFL.txt">Inter</a>
            <a className="hover:underline" href="/static/licenses.md">오픈소스 라이선스</a>
          </footer>
        </main>
      </SidebarInset>
    </SidebarProvider>
  )
}
