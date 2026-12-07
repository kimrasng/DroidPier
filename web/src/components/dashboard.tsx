import type { ReactNode } from "react"
import { LogOut, MonitorSmartphone, RefreshCw, ShieldCheck } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import { ManageUsers, MyAccount } from "@/components/accounts"
import { AddDevices, DeviceCard } from "@/components/devices"
import { Brand, Message, PostForm } from "@/components/shared"
import type { DashboardPage } from "@/page"

function DashboardSection({ id, title, description, children, action }: {
  id: string
  title: string
  description: string
  children: ReactNode
  action?: ReactNode
}) {
  return (
    <section id={id} aria-labelledby={`${id}-title`} className="scroll-mt-6">
      <div className="mb-4 flex items-end justify-between gap-3">
        <div>
          <h2 id={`${id}-title`} className="text-lg font-semibold tracking-tight sm:text-xl">{title}</h2>
          <p className="mt-1 text-sm text-muted-foreground">{description}</p>
        </div>
        {action}
      </div>
      {children}
    </section>
  )
}

export function Dashboard({ page }: { page: DashboardPage }) {
  const viewer = page.Viewer
  const devices = page.Devices ?? []
  const users = page.Users ?? []
  return (
    <>
      <a href="#main" className="sr-only rounded-md bg-white px-4 py-2 focus:not-sr-only focus:absolute focus:top-2 focus:left-2">
        본문으로 이동
      </a>
      <header className="border-b bg-card">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
          <Brand />
          <div className="flex min-w-0 items-center gap-2 sm:gap-3">
            <span className="hidden max-w-36 truncate text-sm font-medium min-[420px]:inline-block">{viewer.DisplayName}</span>
            <Badge variant="secondary">{viewer.Admin ? "관리자" : "멤버"}</Badge>
            <PostForm action="/logout" csrf={page.CSRF}>
              <Button type="submit" size="sm" variant="ghost"><LogOut aria-hidden="true" /> 로그아웃</Button>
            </PostForm>
          </div>
        </div>
      </header>
      <main id="main" className="mx-auto grid max-w-6xl gap-9 px-4 pt-8 pb-10 sm:px-6 sm:pt-12">
        <div className="grid gap-4">
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div>
              <p className="mb-2 text-xs font-semibold text-primary">Android 워크스페이스</p>
              <h1 className="text-3xl font-semibold tracking-tight">기기 대시보드</h1>
              <p className="mt-2 text-sm text-muted-foreground">
                {viewer.Admin ? "기기가 누구에게 할당됐는지 확인하고 사용자를 관리합니다." : "내게 할당된 기기와 연결 방법을 확인합니다."}
              </p>
            </div>
            <Button asChild variant="outline">
              <a href="/"><RefreshCw aria-hidden="true" /> 새로고침</a>
            </Button>
          </div>
          <nav aria-label="대시보드 메뉴" className="flex flex-wrap gap-2 border-b pb-3">
            <Button asChild variant="secondary" size="sm"><a href="#devices">기기 목록</a></Button>
            {viewer.Admin && <Button asChild variant="ghost" size="sm"><a href="#add-device">기기 추가</a></Button>}
            {viewer.Admin && <Button asChild variant="ghost" size="sm"><a href="#users">사용자 관리</a></Button>}
            <Button asChild variant="ghost" size="sm"><a href="#account">내 계정</a></Button>
          </nav>
          {page.Notice && <Message kind="success">{page.Notice}</Message>}
          {page.Error && <Message kind="error">{page.Error}</Message>}
          {page.HostError && <Message kind="info" title="호스트 상태 확인 필요">{page.HostError}</Message>}
          {page.JobBusy && <Message kind="info" title="AVD 작업 진행 중">SDK 다운로드에 시간이 걸릴 수 있습니다. 새로고침하여 상태를 확인하세요.</Message>}
        </div>
        <DashboardSection
          id="devices"
          title="기기 목록"
          description="기기 상태, 할당 사용자, 연결 정보를 확인합니다."
          action={<Badge variant="secondary" className="px-3 py-1 tabular-nums">{devices.length}대</Badge>}
        >
          {devices.length > 0 ? (
            <div className="grid items-start gap-4 lg:grid-cols-2">
              {devices.map((device) => <DeviceCard key={`${device.Kind}:${device.Name}`} device={device} users={users} csrf={page.CSRF} admin={viewer.Admin} />)}
            </div>
          ) : (
            <Card className="border-dashed shadow-none">
              <CardContent className="grid justify-items-center gap-2 py-5 text-center">
                <span className="grid size-12 place-items-center rounded-xl bg-secondary text-primary">
                  <MonitorSmartphone className="size-6" aria-hidden="true" />
                </span>
                <h3 className="mt-1 font-semibold">표시할 기기가 없습니다</h3>
                <p className="text-sm text-muted-foreground">
                  {viewer.Admin ? "기기를 등록하거나 새 AVD를 생성하세요." : "기기 할당이 필요하면 관리자에게 문의하세요."}
                </p>
              </CardContent>
            </Card>
          )}
          <p className="mt-4 flex items-start gap-2 text-xs leading-relaxed text-muted-foreground">
            <ShieldCheck className="size-4 shrink-0" aria-hidden="true" />
            웹 할당은 대시보드에 표시되는 기기를 바꿉니다. SSH 및 ADB 접근 권한은 별도로 관리합니다.
          </p>
        </DashboardSection>
        {viewer.Admin && (
          <DashboardSection id="add-device" title="기기 추가" description="실제 기기를 등록하거나 가상 기기를 준비합니다.">
            <AddDevices csrf={page.CSRF} users={users} busy={page.JobBusy} />
          </DashboardSection>
        )}
        {viewer.Admin && (
          <DashboardSection id="users" title="사용자 관리" description="멤버 계정, 비밀번호와 ADB 공개 키를 관리합니다.">
            <ManageUsers users={users.filter((user) => user.Username !== viewer.Username)} csrf={page.CSRF} />
          </DashboardSection>
        )}
        <DashboardSection id="account" title="내 계정" description={`${viewer.DisplayName} · @${viewer.Username}`}>
          <MyAccount user={viewer} csrf={page.CSRF} />
        </DashboardSection>
        <footer className="flex flex-wrap items-center justify-between gap-3 border-t pt-5 text-xs text-muted-foreground">
          <span>DroidPier · Android 워크스페이스</span>
          <span>
            <a className="hover:underline" href="/static/shadcn-LICENSE.txt">shadcn/ui</a>
            {" · "}
            <a className="hover:underline" href="/static/licenses.md">오픈소스 라이선스</a>
          </span>
        </footer>
      </main>
    </>
  )
}
