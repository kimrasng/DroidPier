import { useId, useState, type ReactNode } from "react"
import { Check, KeyRound, Laptop as LaptopIcon, Link2, Mail, MoreHorizontal, RefreshCw, Smartphone, Terminal, UserPlus, UserRound, Users } from "lucide-react"
import { Avatar, AvatarFallback } from "@/components/ui/avatar"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card } from "@/components/ui/card"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import {
  ConfirmSubmit, CopyLine, EmptyState, InputField, Message, PagePanel, PostForm, PublicKeyField, StatusDot, SubmitButton, formatTime, initials,
  type Tone,
} from "@/components/shared"
import { cn } from "@/lib/utils"
import type { Account, DashboardPage, Install, Invite, Laptop, Link } from "@/page"

const passwordHelp = "12~72바이트로 입력하세요."

const ttlLabels: Record<string, string> = { "24h": "24시간", "72h": "72시간", "168h": "7일" }

function ChoiceField({ id, name, label, value, onChange, options, hint }: {
  id: string
  name: string
  label: string
  value: string
  onChange: (value: string) => void
  options: Record<string, string>
  hint?: string
}) {
  return (
    <div className="grid min-w-0 content-start gap-2">
      <Label htmlFor={id}>{label}</Label>
      <input type="hidden" name={name} value={value} />
      <Select value={value} onValueChange={onChange}>
        <SelectTrigger id={id} className="w-full min-w-0" aria-describedby={hint ? `${id}-hint` : undefined}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {Object.entries(options).map(([key, text]) => <SelectItem key={key} value={key}>{text}</SelectItem>)}
        </SelectContent>
      </Select>
      {hint && <p id={`${id}-hint`} className="text-xs leading-relaxed text-muted-foreground">{hint}</p>}
    </div>
  )
}

function UserAvatar({ name, className }: { name: string; className?: string }) {
  return (
    <Avatar className={cn("size-8 rounded-lg border", className)}>
      <AvatarFallback className="rounded-lg text-xs font-semibold">{initials(name)}</AvatarFallback>
    </Avatar>
  )
}

export function InviteDialog({ csrf, mail, mailHelp }: { csrf: string; mail: boolean; mailHelp: string }) {
  const [role, setRole] = useState("member")
  const [ttl, setTTL] = useState("72h")
  const roleId = useId()
  const ttlId = useId()
  return (
    <Dialog>
      <DialogTrigger asChild>
        <Button size="sm" className="h-9"><UserPlus aria-hidden="true" /> 사용자 초대</Button>
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>사용자 초대</DialogTitle>
          <DialogDescription>1회용 초대 링크를 만듭니다. 받은 사람이 직접 사용자 이름과 비밀번호를 정하고, 가입하면 바로 노트북 연결 방법을 봅니다.</DialogDescription>
        </DialogHeader>
        <PostForm action="/invites/create" csrf={csrf} className="grid gap-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <ChoiceField id={roleId} name="role" label="역할" value={role} onChange={setRole} options={{ member: "멤버", admin: "관리자" }} />
            <ChoiceField id={ttlId} name="ttl" label="유효 기간" value={ttl} onChange={setTTL} options={ttlLabels} />
          </div>
          <InputField name="name" label="이름 또는 메모" placeholder="선택 · 예: 김민지, QA 팀" autoComplete="off" hint="가입 화면의 표시 이름으로 미리 채워집니다." />
          <InputField name="email" label="이메일" type="email" placeholder="선택" autoComplete="off"
            hint={mail ? "입력하면 초대 메일도 보냅니다. 링크는 항상 화면에 표시됩니다." : mailHelp} />
          {role === "admin" && <Message kind="info">관리자는 사용자, 기기, AVD를 모두 관리할 수 있습니다.</Message>}
          <DialogFooter>
            <SubmitButton>초대 링크 만들기</SubmitButton>
          </DialogFooter>
        </PostForm>
      </DialogContent>
    </Dialog>
  )
}

// LinkDialog shows a just-created invite or reset link once, right after the redirect.
function LinkDialog({ link }: { link: Link }) {
  const [open, setOpen] = useState(true)
  const target = link.Kind === "reset" ? `@${link.Username}` : (link.Name || link.Email || "새 사용자")
  const title = link.Kind === "reset" ? "비밀번호 재설정 링크" : `초대 링크${link.Admin ? " · 관리자" : ""}`
  let delivery = "링크를 복사해 직접 전달하세요."
  if (link.Mailed) delivery = `${link.Email}(으)로 메일을 보냈습니다. 링크를 복사해 전달할 수도 있습니다.`
  else if (link.MailError) delivery = `메일을 보내지 못했습니다(${link.MailError}). 링크를 복사해 전달하세요.`
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader>
          <span className="mb-1 grid size-10 place-items-center rounded-full border bg-muted/50 text-muted-foreground">
            {link.Mailed ? <Mail className="size-4" aria-hidden="true" /> : <Link2 className="size-4" aria-hidden="true" />}
          </span>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{target} · {delivery}</DialogDescription>
        </DialogHeader>
        <CopyLine label={`${formatTime(link.Expires)}까지 한 번만 사용할 수 있습니다.`} text={link.URL} />
        {link.MailError && <Message kind="error">{link.MailError}</Message>}
        <p className="text-xs leading-relaxed text-muted-foreground">
          링크를 가진 사람은 누구나 {link.Kind === "reset" ? "이 계정의 비밀번호를 바꿀 수 있습니다" : "가입할 수 있습니다"}. 창을 닫으면 다시 볼 수 없으며, 필요하면 새 링크를 만드세요.
        </p>
        <DialogFooter>
          <Button variant="outline" onClick={() => setOpen(false)}>닫기</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function InstallDialog({ install }: { install: Install }) {
  const [open, setOpen] = useState(true)
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogContent className="sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>@{install.Username}의 노트북 설치 명령</DialogTitle>
          <DialogDescription>사용자에게 직접 전달하세요. 다른 사람이 먼저 실행하면 그 PC가 이 계정으로 연결됩니다.</DialogDescription>
        </DialogHeader>
        <InstallCommand install={install} />
        <DialogFooter>
          <Button variant="outline" onClick={() => setOpen(false)}>닫기</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

const inviteStatus: Record<Invite["Status"], { label: string; tone: Tone }> = {
  pending: { label: "대기 중", tone: "pending" },
  used: { label: "가입함", tone: "running" },
  expired: { label: "만료됨", tone: "stopped" },
  revoked: { label: "취소됨", tone: "error" },
}

function RoleBadge({ admin }: { admin: boolean }) {
  return <Badge variant={admin ? "default" : "secondary"} className="rounded-md">{admin ? "관리자" : "멤버"}</Badge>
}

function InviteRow({ invite, csrf, mail }: { invite: Invite; csrf: string; mail: boolean }) {
  const revokeId = useId()
  const status = inviteStatus[invite.Status]
  const title = invite.Name || invite.Email || "이름 없음"
  return (
    <TableRow>
      <TableCell className="max-w-80 pl-4">
        <div className="flex min-w-0 items-center gap-3">
          <UserAvatar name={title} />
          <div className="min-w-0">
            <div className="truncate font-medium" title={title}>{title}</div>
            <div className="truncate text-xs text-muted-foreground">
              {invite.Name && invite.Email ? `${invite.Email} · ` : ""}{invite.CreatedBy ? `@${invite.CreatedBy}` : "CLI"} · {formatTime(invite.Created)}
            </div>
          </div>
        </div>
      </TableCell>
      <TableCell><RoleBadge admin={invite.Admin} /></TableCell>
      <TableCell>
        <StatusDot status={invite.UsedBy ? `${status.label} · @${invite.UsedBy}` : status.label} tone={status.tone} />
      </TableCell>
      <TableCell className="hidden text-xs text-muted-foreground md:table-cell">{invite.Status === "used" ? "—" : formatTime(invite.Expires)}</TableCell>
      <TableCell className="pr-3 text-right">
        {invite.Status === "pending" && (
          <div className="flex justify-end gap-1">
            <PostForm action="/invites/resend" csrf={csrf} hidden={{ id: invite.ID }}>
              <SubmitButton variant="ghost" size="sm" className="text-muted-foreground">
                {mail && invite.Email ? <><Mail aria-hidden="true" /> 다시 보내기</> : <><RefreshCw aria-hidden="true" /> 새 링크</>}
              </SubmitButton>
            </PostForm>
            <PostForm id={revokeId} action="/invites/revoke" csrf={csrf} hidden={{ id: invite.ID }}>
              <ConfirmSubmit
                formId={revokeId}
                title="초대를 취소할까요?"
                description="이 초대 링크로는 더 이상 가입할 수 없습니다."
                confirmLabel="초대 취소"
                destructive
                trigger={<Button type="button" variant="ghost" size="sm" className="text-muted-foreground hover:text-destructive">취소</Button>}
              />
            </PostForm>
          </div>
        )}
      </TableCell>
    </TableRow>
  )
}

function InvitesTable({ invites, csrf, mail, action }: { invites: Invite[]; csrf: string; mail: boolean; action: ReactNode }) {
  if (invites.length === 0) {
    return (
      <EmptyState icon={<Link2 aria-hidden="true" />} title="초대가 없습니다">
        <p>초대 링크를 만들면 받은 사람이 직접 계정을 만들고 바로 노트북을 연결합니다.</p>
        {action}
      </EmptyState>
    )
  }
  return (
    <div className="grid gap-2">
      <div className="overflow-hidden rounded-lg border">
        <Table>
          <TableHeader>
            <TableRow className="bg-muted/30 hover:bg-muted/30">
              <TableHead className="pl-4">대상</TableHead>
              <TableHead>역할</TableHead>
              <TableHead>상태</TableHead>
              <TableHead className="hidden md:table-cell">만료</TableHead>
              <TableHead className="text-right"><span className="sr-only">작업</span></TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {invites.map((invite) => <InviteRow key={invite.ID} invite={invite} csrf={csrf} mail={mail} />)}
          </TableBody>
        </Table>
      </div>
      <p className="text-xs text-muted-foreground">링크는 만든 직후에만 볼 수 있습니다. 새 링크를 만들면 이전 링크는 쓸 수 없습니다.</p>
    </div>
  )
}

function detectedOS() {
  const agent = navigator.userAgent
  if (/Windows/i.test(agent)) return "windows"
  if (/Mac OS X|Macintosh/i.test(agent)) return "macos"
  return "linux"
}

export function InstallCommand({ install }: { install: Install }) {
  const expires = `${formatTime(install.Expires)}까지 한 번만 사용할 수 있습니다.`
  return (
    <Tabs defaultValue={detectedOS()} className="gap-3">
      <TabsList>
        <TabsTrigger value="macos">macOS</TabsTrigger>
        <TabsTrigger value="linux">Linux</TabsTrigger>
        <TabsTrigger value="windows">Windows</TabsTrigger>
      </TabsList>
      <TabsContent value="macos">
        <CopyLine label={`터미널에 붙여 넣으세요. ${expires}`} text={install.Command} />
      </TabsContent>
      <TabsContent value="linux">
        <CopyLine label={`터미널에 붙여 넣으세요. ${expires}`} text={install.Command} />
      </TabsContent>
      <TabsContent value="windows">
        <CopyLine label={`PowerShell에 붙여 넣으세요(관리자 권한 불필요). ${expires}`} text={install.PowerShell} />
      </TabsContent>
    </Tabs>
  )
}

function LaptopItem({ laptop, csrf }: { laptop: Laptop; csrf: string }) {
  const formId = useId()
  return (
    <li className="flex items-center gap-3 px-3 py-2.5">
      <span className="grid size-8 shrink-0 place-items-center rounded-md border bg-muted/40 text-muted-foreground">
        <LaptopIcon className="size-4" aria-hidden="true" />
      </span>
      <div className="min-w-0 flex-1">
        <div className="truncate text-sm font-medium" title={laptop.Name}>{laptop.Name}</div>
        <div className="truncate text-xs text-muted-foreground">연결 {laptop.Created} · 최근 확인 {laptop.LastSeen}</div>
      </div>
      <PostForm id={formId} action="/laptops/revoke" csrf={csrf} hidden={{ id: laptop.ID }}>
        <ConfirmSubmit
          formId={formId}
          title={`${laptop.Name} 연결을 해제할까요?`}
          description="이 노트북의 인증 정보와 SSH 포워딩 권한이 바로 철회됩니다. 노트북의 에이전트는 다음 확인 때 연결된 기기를 정리합니다."
          confirmLabel="연결 해제"
          destructive
          trigger={<Button type="button" variant="ghost" size="sm" className="text-muted-foreground hover:text-destructive">연결 해제</Button>}
        />
      </PostForm>
    </li>
  )
}

export function LaptopList({ laptops, csrf }: { laptops: Laptop[]; csrf: string }) {
  if (laptops.length === 0) {
    return <p className="rounded-lg border border-dashed px-3 py-4 text-center text-sm text-muted-foreground">연결된 노트북이 없습니다.</p>
  }
  return (
    <ul className="divide-y rounded-lg border">
      {laptops.map((laptop) => <LaptopItem key={laptop.ID} laptop={laptop} csrf={csrf} />)}
    </ul>
  )
}

type RowDialog = "reset" | "key" | "disable" | "laptops" | null

function UserRow({ user, csrf, laptops, installHelp, mail }: { user: Account; csrf: string; laptops: Laptop[]; installHelp: string; mail: boolean }) {
  const [dialog, setDialog] = useState<RowDialog>(null)
  const stateForm = useId()
  const installForm = useId()
  const resetForm = useId()
  const close = (open: boolean) => { if (!open) setDialog(null) }
  return (
    <TableRow>
      <TableCell className="max-w-80 pl-4">
        <div className="flex min-w-0 items-center gap-3">
          <UserAvatar name={user.DisplayName} />
          <div className="min-w-0">
            <div className="truncate font-medium" title={user.DisplayName}>{user.DisplayName}</div>
            <div className="truncate text-xs text-muted-foreground">@{user.Username}{user.Email && ` · ${user.Email}`}</div>
          </div>
        </div>
      </TableCell>
      <TableCell><RoleBadge admin={user.Admin} /></TableCell>
      <TableCell><StatusDot status={user.Disabled ? "비활성" : "활성"} tone={user.Disabled ? "stopped" : "running"} /></TableCell>
      <TableCell className="hidden text-sm md:table-cell">
        {user.HasKey ? <span className="inline-flex items-center gap-1"><Check className="size-3.5 text-emerald-500" aria-hidden="true" />등록됨</span> : <span className="text-muted-foreground">없음</span>}
      </TableCell>
      <TableCell className="hidden text-sm tabular-nums md:table-cell">{laptops.length ? `${laptops.length}대` : <span className="text-muted-foreground">없음</span>}</TableCell>
      <TableCell className="pr-3 text-right">
        <PostForm id={installForm} action="/users/install" csrf={csrf} hidden={{ username: user.Username }}>{null}</PostForm>
        <PostForm id={resetForm} action="/users/reset" csrf={csrf} hidden={{ username: user.Username }}>{null}</PostForm>
        <PostForm id={stateForm} action="/users/state" csrf={csrf} hidden={{ username: user.Username, action: user.Disabled ? "enable" : "disable" }}>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button type="button" variant="ghost" size="icon" className="size-8 text-muted-foreground" aria-label={`${user.DisplayName} 작업`}>
                <MoreHorizontal aria-hidden="true" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-56">
              <DropdownMenuLabel className="truncate text-xs font-normal text-muted-foreground">@{user.Username}</DropdownMenuLabel>
              <DropdownMenuItem disabled={user.Disabled} onSelect={() => setDialog("reset")}><Link2 aria-hidden="true" /> 비밀번호 재설정 링크</DropdownMenuItem>
              <DropdownMenuItem onSelect={() => setDialog("key")}><KeyRound aria-hidden="true" /> ADB 공개 키 변경</DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem
                disabled={user.Disabled || !!installHelp}
                onSelect={() => (document.getElementById(installForm) as HTMLFormElement | null)?.requestSubmit()}
              >
                <Terminal aria-hidden="true" /> 노트북 설치 명령 발급
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={() => setDialog("laptops")}><LaptopIcon aria-hidden="true" /> 연결된 노트북</DropdownMenuItem>
              <DropdownMenuSeparator />
              {user.Disabled ? (
                <DropdownMenuItem onSelect={() => (document.getElementById(stateForm) as HTMLFormElement | null)?.requestSubmit()}>
                  계정 활성화
                </DropdownMenuItem>
              ) : (
                <DropdownMenuItem variant="destructive" onSelect={() => setDialog("disable")}>계정 비활성화</DropdownMenuItem>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        </PostForm>
        <ConfirmSubmit
          formId={stateForm}
          open={dialog === "disable"}
          onOpenChange={close}
          title={`${user.DisplayName} 계정을 비활성화할까요?`}
          description="이 사용자는 로그인할 수 없고 현재 세션이 종료됩니다. 설치 명령으로 연결한 노트북의 SSH 포워딩 권한도 중지됩니다. 서버의 다른 SSH 계정 권한은 별도로 정리해야 합니다."
          confirmLabel="비활성화"
          destructive
        />
        <ConfirmSubmit
          formId={resetForm}
          open={dialog === "reset"}
          onOpenChange={close}
          title={`${user.DisplayName} 비밀번호 재설정 링크를 만들까요?`}
          description={`1시간 동안 한 번 쓸 수 있는 링크를 만들고 이전 재설정 링크는 무효로 합니다. ${mail && user.Email ? `${user.Email}(으)로 메일도 보냅니다.` : "링크를 복사해 사용자에게 직접 전달하세요."} 사용자가 새 비밀번호를 정하면 기존 세션이 모두 종료됩니다.`}
          confirmLabel="링크 만들기"
        />
        <Dialog open={dialog === "key"} onOpenChange={close}>
          <DialogContent className="text-left">
            <DialogHeader>
              <DialogTitle>{user.DisplayName} ADB 공개 키</DialogTitle>
              <DialogDescription>{user.HasKey ? "새 키를 입력하면 기존 키를 대체합니다." : "등록된 키가 없습니다."}</DialogDescription>
            </DialogHeader>
            <PostForm action="/users/key" csrf={csrf} hidden={{ username: user.Username }} className="grid gap-4">
              <PublicKeyField />
              <DialogFooter><SubmitButton>저장</SubmitButton></DialogFooter>
            </PostForm>
          </DialogContent>
        </Dialog>
        <Dialog open={dialog === "laptops"} onOpenChange={close}>
          <DialogContent className="text-left">
            <DialogHeader>
              <DialogTitle>{user.DisplayName}의 노트북</DialogTitle>
              <DialogDescription>연결을 해제하면 해당 노트북의 인증 정보와 SSH 포워딩 권한이 철회됩니다.</DialogDescription>
            </DialogHeader>
            <LaptopList laptops={laptops} csrf={csrf} />
          </DialogContent>
        </Dialog>
      </TableCell>
    </TableRow>
  )
}

function UsersTable({ users, csrf, action, laptops, installHelp, mail }: {
  users: Account[]
  csrf: string
  action: ReactNode
  laptops: Laptop[]
  installHelp: string
  mail: boolean
}) {
  if (users.length === 0) {
    return (
      <EmptyState icon={<UserPlus aria-hidden="true" />} title="아직 멤버가 없습니다">
        <p>초대 링크로 멤버가 가입하면 기기를 할당할 수 있습니다.</p>
        {action}
      </EmptyState>
    )
  }
  return (
    <div className="overflow-hidden rounded-lg border">
      <Table>
        <TableHeader>
          <TableRow className="bg-muted/30 hover:bg-muted/30">
            <TableHead className="pl-4">사용자</TableHead>
            <TableHead>역할</TableHead>
            <TableHead>상태</TableHead>
            <TableHead className="hidden md:table-cell">ADB 공개 키</TableHead>
            <TableHead className="hidden md:table-cell">노트북</TableHead>
            <TableHead className="w-12"><span className="sr-only">작업</span></TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {users.map((user) => (
            <UserRow
              key={user.Username}
              user={user}
              csrf={csrf}
              installHelp={installHelp}
              mail={mail}
              laptops={laptops.filter((laptop) => laptop.Owner === user.Username)}
            />
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

function Count({ children }: { children: ReactNode }) {
  return <span className="ml-1 rounded-full bg-muted px-1.5 text-[11px] font-medium text-muted-foreground tabular-nums">{children}</span>
}

export function UsersPanel({ page, fresh }: { page: DashboardPage; fresh: boolean }) {
  const viewer = page.Viewer
  const members = (page.Users ?? []).filter((user) => user.Username !== viewer.Username)
  const invites = page.Invites ?? []
  const pending = invites.filter((invite) => invite.Status === "pending").length
  const invite = <InviteDialog csrf={page.CSRF} mail={page.Mail} mailHelp={page.MailHelp} />
  const link = fresh ? page.Link : null
  return (
    <PagePanel
      icon={<Users aria-hidden="true" />}
      title="사용자"
      description="초대 링크로 멤버를 추가하고, 계정과 연결된 노트북을 관리합니다."
      actions={invite}
    >
      {link && <LinkDialog link={link} />}
      {fresh && page.Install && page.Install.Username !== viewer.Username && <InstallDialog install={page.Install} />}
      <Tabs defaultValue={link?.Kind === "invite" ? "invites" : "users"} className="gap-4">
        <TabsList>
          <TabsTrigger value="users">사용자<Count>{members.length}</Count></TabsTrigger>
          <TabsTrigger value="invites">초대{pending > 0 && <Count>대기 {pending}</Count>}</TabsTrigger>
        </TabsList>
        <TabsContent value="users">
          <UsersTable users={members} csrf={page.CSRF} action={invite} laptops={page.Laptops ?? []} installHelp={page.InstallHelp} mail={page.Mail} />
        </TabsContent>
        <TabsContent value="invites">
          <InvitesTable invites={invites} csrf={page.CSRF} mail={page.Mail} action={invite} />
        </TabsContent>
      </Tabs>
    </PagePanel>
  )
}

function SettingCard({ icon, title, description, children, footer }: {
  icon: ReactNode
  title: string
  description: string
  children: ReactNode
  footer?: ReactNode
}) {
  return (
    <Card className="min-w-0 gap-0 py-0 shadow-none">
      <div className="flex items-start gap-3 p-5 pb-4">
        <span className="grid size-8 shrink-0 place-items-center rounded-md border bg-muted/40 text-muted-foreground [&>svg]:size-4">{icon}</span>
        <div className="min-w-0">
          <h2 className="text-sm font-semibold">{title}</h2>
          <p className="mt-0.5 text-xs leading-relaxed text-muted-foreground">{description}</p>
        </div>
      </div>
      <div className="grid flex-1 content-start gap-4 px-5 pb-5">{children}</div>
      {footer && <div className="flex justify-end gap-2 border-t bg-muted/20 px-5 py-3">{footer}</div>}
    </Card>
  )
}

export function AccountPanel({ page }: { page: DashboardPage }) {
  const user = page.Viewer
  const csrf = page.CSRF
  const laptops = (page.Laptops ?? []).filter((laptop) => laptop.Owner === user.Username)
  return (
    <PagePanel
      icon={<UserRound aria-hidden="true" />}
      title="내 계정"
      description={`${user.DisplayName} · @${user.Username} · ${user.Admin ? "관리자" : "멤버"}`}
      className="lg:grid-cols-2"
    >
      <PostForm action="/account/email" csrf={csrf} className="contents">
        <SettingCard icon={<Mail aria-hidden="true" />} title="이메일" description="관리자가 비밀번호 재설정 링크를 만들면 이 주소로 받습니다. 비워서 저장하면 삭제됩니다."
          footer={<SubmitButton size="sm">저장</SubmitButton>}>
          <InputField name="email" label="이메일 주소" type="email" defaultValue={user.Email} autoComplete="email" placeholder="name@example.com" />
        </SettingCard>
      </PostForm>
      <SettingCard icon={<LaptopIcon aria-hidden="true" />} title="연결된 노트북" description="설치 명령으로 연결한 개발 PC입니다. 연결을 해제하면 인증 정보와 SSH 포워딩 권한이 바로 철회됩니다."
        footer={<Button asChild size="sm" variant="outline"><a href="#welcome">노트북 연결</a></Button>}>
        <LaptopList laptops={laptops} csrf={csrf} />
      </SettingCard>
      <PostForm action="/account/password" csrf={csrf} className="contents">
        <SettingCard icon={<KeyRound aria-hidden="true" />} title="비밀번호 변경" description="변경하면 모든 세션이 종료되어 새 비밀번호로 다시 로그인해야 합니다."
          footer={<SubmitButton size="sm">변경</SubmitButton>}>
          <InputField name="current_password" label="현재 비밀번호" type="password" autoComplete="current-password" required />
          <InputField name="password" label="새 비밀번호" type="password" autoComplete="new-password" hint={passwordHelp} required />
        </SettingCard>
      </PostForm>
      <PostForm action="/account/key" csrf={csrf} className="contents">
        <SettingCard icon={<Terminal aria-hidden="true" />} title="ADB 공개 키"
          description="새 AVD를 만들 때 쓰는 adbkey.pub입니다. 노트북을 연결하면 자동으로 등록되며, 이미 만든 AVD는 처음 부팅할 때 등록된 키를 계속 씁니다."
          footer={<SubmitButton size="sm">저장</SubmitButton>}>
          <div className="flex items-center gap-2 text-sm">
            <StatusDot status={user.HasKey ? "등록됨" : "미등록"} tone={user.HasKey ? "running" : "pending"} />
          </div>
          <PublicKeyField />
        </SettingCard>
      </PostForm>
    </PagePanel>
  )
}

function Step({ n, done, title, description, children }: { n: number; done: boolean; title: string; description: string; children?: ReactNode }) {
  return (
    <li className="relative flex gap-4 rounded-lg border p-4 sm:p-5">
      <span className={cn("grid size-7 shrink-0 place-items-center rounded-full border text-xs font-semibold tabular-nums",
        done ? "border-emerald-500/40 bg-emerald-500/15 text-emerald-600 dark:text-emerald-400" : "bg-muted/50")}>
        {done ? <Check className="size-3.5" aria-label="완료" /> : n}
      </span>
      <div className="grid min-w-0 flex-1 gap-3">
        <div>
          <h2 className="text-sm font-semibold">{title}</h2>
          <p className="mt-0.5 text-sm leading-relaxed text-muted-foreground">{description}</p>
        </div>
        {children}
      </div>
    </li>
  )
}

export function WelcomePanel({ page }: { page: DashboardPage }) {
  const viewer = page.Viewer
  const install = page.Install?.Username === viewer.Username ? page.Install : null
  const laptops = (page.Laptops ?? []).filter((laptop) => laptop.Owner === viewer.Username)
  const devices = (page.Devices ?? []).filter((device) => viewer.Admin ? device.Owner === viewer.Username : true)
  const welcome = !!page.Notice && !!install
  return (
    <PagePanel
      icon={<LaptopIcon aria-hidden="true" />}
      title={welcome ? `환영합니다, ${viewer.DisplayName}님` : "노트북 연결"}
      description="개발 PC를 한 번 연결하면 할당된 원격 기기가 Android Studio에 자동으로 나타납니다."
    >
      <ol className="grid max-w-3xl gap-3">
        <Step n={1} done={viewer.HasKey} title="ADB 공개 키"
          description={viewer.HasKey ? "등록되어 있습니다. 새 AVD는 이 키로 처음 부팅합니다." : "노트북을 연결하면 Android Studio의 adbkey.pub가 자동으로 등록됩니다."}>
          {!viewer.HasKey && <a href="#account" className="w-fit text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline">직접 붙여 넣으려면 내 계정으로</a>}
        </Step>
        <Step n={2} done={laptops.length > 0} title="노트북 연결"
          description="운영체제를 고르고 명령을 터미널(Windows는 PowerShell)에 붙여 넣으세요. remote-android를 설치하고 이 계정에 연결합니다. 관리자 권한은 필요하지 않습니다.">
          {page.InstallHelp ? (
            <Message kind="info">{page.InstallHelp}</Message>
          ) : install ? (
            <InstallCommand install={install} />
          ) : (
            <PostForm action="/account/install" csrf={page.CSRF}>
              <SubmitButton size="sm"><Terminal aria-hidden="true" /> 설치 명령 만들기</SubmitButton>
            </PostForm>
          )}
          {install && !page.InstallHelp && (
            <PostForm action="/account/install" csrf={page.CSRF}>
              <SubmitButton size="sm" variant="ghost" className="-ml-2 text-muted-foreground"><RefreshCw aria-hidden="true" /> 새 설치 명령 만들기</SubmitButton>
            </PostForm>
          )}
          {laptops.length > 0 && <LaptopList laptops={laptops} csrf={page.CSRF} />}
        </Step>
        <Step n={3} done={devices.length > 0} title="기기 사용"
          description={devices.length > 0 ? `할당된 기기 ${devices.length}대가 연결한 노트북에서 자동으로 연결됩니다. Android Studio의 기기 목록에서 선택하세요.` : "관리자가 기기를 할당하면 연결한 노트북에서 자동으로 연결됩니다."}>
          <Button asChild size="sm" variant="outline" className="w-fit"><a href="#devices"><Smartphone aria-hidden="true" /> 기기 보기</a></Button>
        </Step>
      </ol>
    </PagePanel>
  )
}
