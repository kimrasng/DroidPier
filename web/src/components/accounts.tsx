import { useId, useState } from "react"
import { KeyRound, Laptop as LaptopIcon, MoreHorizontal, Plus, UserPlus } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { ConfirmSubmit, CopyLine, EmptyState, InputField, Message, PostForm, PublicKeyField, SubmitButton } from "@/components/shared"
import type { Account, DashboardPage, Install, Laptop } from "@/page"

const passwordHelp = "12~72바이트로 입력하세요."

export function AddUserDialog({ csrf }: { csrf: string }) {
  return (
    <Dialog>
      <DialogTrigger asChild>
        <Button><Plus aria-hidden="true" /> 사용자 추가</Button>
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>사용자 추가</DialogTitle>
          <DialogDescription>멤버 계정을 만들고, 가능하면 ADB 공개 키도 함께 등록하세요.</DialogDescription>
        </DialogHeader>
        <PostForm action="/users/add" csrf={csrf} className="grid gap-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <InputField name="username" label="사용자 이름" autoComplete="off" required />
            <InputField name="display_name" label="표시 이름" placeholder="선택" autoComplete="off" />
          </div>
          <InputField name="password" label="임시 비밀번호" type="password" autoComplete="new-password" hint={passwordHelp} required />
          <PublicKeyField optional />
          <SubmitButton className="justify-self-end">추가</SubmitButton>
        </PostForm>
      </DialogContent>
    </Dialog>
  )
}

export function InstallCommand({ install }: { install: Install }) {
  return <CopyLine label={`${install.Expires}까지 한 번만 사용할 수 있습니다. 개발 PC의 터미널에서 실행하세요.`} text={install.Command} />
}

function LaptopItem({ laptop, csrf }: { laptop: Laptop; csrf: string }) {
  const formId = useId()
  return (
    <li className="flex items-center gap-3 rounded-md border px-3 py-2">
      <LaptopIcon className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
      <div className="min-w-0 flex-1">
        <div className="truncate text-sm font-medium">{laptop.Name}</div>
        <div className="text-xs text-muted-foreground">연결 {laptop.Created} · 최근 확인 {laptop.LastSeen}</div>
      </div>
      <PostForm id={formId} action="/laptops/revoke" csrf={csrf} hidden={{ id: laptop.ID }}>
        <ConfirmSubmit
          formId={formId}
          title={`${laptop.Name} 연결을 해제할까요?`}
          description="이 노트북의 인증 정보와 SSH 전달 권한이 바로 철회됩니다. 노트북의 에이전트는 다음 확인 때 연결된 기기를 정리합니다."
          confirmLabel="연결 해제"
          destructive
          trigger={<Button type="button" variant="outline" size="sm">연결 해제</Button>}
        />
      </PostForm>
    </li>
  )
}

export function LaptopList({ laptops, csrf }: { laptops: Laptop[]; csrf: string }) {
  if (laptops.length === 0) {
    return <p className="text-sm text-muted-foreground">연결된 노트북이 없습니다.</p>
  }
  return (
    <ul className="grid gap-2">
      {laptops.map((laptop) => <LaptopItem key={laptop.ID} laptop={laptop} csrf={csrf} />)}
    </ul>
  )
}

type RowDialog = "password" | "key" | "disable" | "laptops" | null

function UserRow({ user, csrf, laptops, installHelp }: { user: Account; csrf: string; laptops: Laptop[]; installHelp: string }) {
  const [dialog, setDialog] = useState<RowDialog>(null)
  const stateForm = useId()
  const installForm = useId()
  const close = (open: boolean) => { if (!open) setDialog(null) }
  return (
    <TableRow>
      <TableCell>
        <div className="font-medium">{user.DisplayName}</div>
        <div className="text-xs text-muted-foreground">@{user.Username}</div>
      </TableCell>
      <TableCell>
        <Badge variant={user.Disabled ? "outline" : "secondary"}>{user.Disabled ? "비활성" : "활성"}</Badge>
      </TableCell>
      <TableCell className="text-muted-foreground">{user.HasKey ? "등록됨" : "없음"}</TableCell>
      <TableCell className="tabular-nums text-muted-foreground">{laptops.length ? `${laptops.length}대` : "없음"}</TableCell>
      <TableCell className="text-right">
        <PostForm id={installForm} action="/users/install" csrf={csrf} hidden={{ username: user.Username }}>{null}</PostForm>
        <PostForm id={stateForm} action="/users/state" csrf={csrf} hidden={{ username: user.Username, action: user.Disabled ? "enable" : "disable" }}>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button type="button" variant="ghost" size="icon" aria-label={`${user.DisplayName} 작업`}>
                <MoreHorizontal aria-hidden="true" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem onSelect={() => setDialog("password")}>비밀번호 재설정</DropdownMenuItem>
              <DropdownMenuItem onSelect={() => setDialog("key")}>ADB 공개 키 변경</DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem
                disabled={user.Disabled || !!installHelp}
                onSelect={() => (document.getElementById(installForm) as HTMLFormElement | null)?.requestSubmit()}
              >
                노트북 설치 명령 발급
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={() => setDialog("laptops")}>연결된 노트북</DropdownMenuItem>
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
          description="이 사용자는 로그인할 수 없고 현재 세션이 종료됩니다. 설치 명령으로 연결한 노트북의 SSH 전달 권한도 중지됩니다. 서버의 다른 SSH 계정 권한은 별도로 정리해야 합니다."
          confirmLabel="비활성화"
          destructive
        />
        <Dialog open={dialog === "password"} onOpenChange={close}>
          <DialogContent className="text-left">
            <DialogHeader>
              <DialogTitle>{user.DisplayName} 비밀번호 재설정</DialogTitle>
              <DialogDescription>새 비밀번호를 사용자에게 직접 전달하세요.</DialogDescription>
            </DialogHeader>
            <PostForm action="/users/password" csrf={csrf} hidden={{ username: user.Username }} className="grid gap-4">
              <InputField name="password" label="새 비밀번호" type="password" autoComplete="new-password" hint={passwordHelp} required />
              <SubmitButton className="justify-self-end">변경</SubmitButton>
            </PostForm>
          </DialogContent>
        </Dialog>
        <Dialog open={dialog === "key"} onOpenChange={close}>
          <DialogContent className="text-left">
            <DialogHeader>
              <DialogTitle>{user.DisplayName} ADB 공개 키</DialogTitle>
              <DialogDescription>{user.HasKey ? "새 키를 입력하면 기존 키를 대체합니다." : "등록된 키가 없습니다."}</DialogDescription>
            </DialogHeader>
            <PostForm action="/users/key" csrf={csrf} hidden={{ username: user.Username }} className="grid gap-4">
              <PublicKeyField />
              <SubmitButton className="justify-self-end">저장</SubmitButton>
            </PostForm>
          </DialogContent>
        </Dialog>
        <Dialog open={dialog === "laptops"} onOpenChange={close}>
          <DialogContent className="text-left">
            <DialogHeader>
              <DialogTitle>{user.DisplayName}의 노트북</DialogTitle>
              <DialogDescription>연결을 해제하면 해당 노트북의 인증 정보와 SSH 전달 권한이 철회됩니다.</DialogDescription>
            </DialogHeader>
            <LaptopList laptops={laptops} csrf={csrf} />
          </DialogContent>
        </Dialog>
      </TableCell>
    </TableRow>
  )
}

export function UsersTable({ users, csrf, action, laptops, installHelp }: {
  users: Account[]
  csrf: string
  action: React.ReactNode
  laptops: Laptop[]
  installHelp: string
}) {
  if (users.length === 0) {
    return (
      <EmptyState icon={<UserPlus className="size-5" aria-hidden="true" />} title="아직 멤버가 없습니다">
        <p>멤버를 추가하면 기기를 할당할 수 있습니다.</p>
        {action}
      </EmptyState>
    )
  }
  return (
    <div className="rounded-lg border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>사용자</TableHead>
            <TableHead>상태</TableHead>
            <TableHead>ADB 공개 키</TableHead>
            <TableHead>노트북</TableHead>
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
              laptops={laptops.filter((laptop) => laptop.Owner === user.Username)}
            />
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

function LaptopCard({ page }: { page: DashboardPage }) {
  const viewer = page.Viewer
  const install = page.Install?.Username === viewer.Username ? page.Install : null
  const laptops = (page.Laptops ?? []).filter((laptop) => laptop.Owner === viewer.Username)
  return (
    <Card className="lg:col-span-2">
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <LaptopIcon className="size-4" aria-hidden="true" />
          <h2 className="text-base">노트북 연결</h2>
          <Badge variant={laptops.length ? "secondary" : "outline"}>{laptops.length ? `${laptops.length}대 연결됨` : "미연결"}</Badge>
        </CardTitle>
        <CardDescription>
          설치 명령을 개발 PC의 터미널에서 한 번 실행하면 <code className="font-mono text-xs">remote-android</code>를 설치하고 ADB 공개 키를 등록한 뒤, 할당된 기기를 백그라운드에서 계속 연결합니다. SSH 설정이나 서버 계정은 필요하지 않습니다.
        </CardDescription>
      </CardHeader>
      <CardContent className="grid gap-4">
        {install && <InstallCommand install={install} />}
        {page.InstallHelp && <Message kind="info">{page.InstallHelp}</Message>}
        <LaptopList laptops={laptops} csrf={page.CSRF} />
      </CardContent>
      <CardFooter className="justify-end">
        <PostForm action="/account/install" csrf={page.CSRF}>
          <SubmitButton disabled={!!page.InstallHelp}>{install ? "새 설치 명령 만들기" : "설치 명령 만들기"}</SubmitButton>
        </PostForm>
      </CardFooter>
    </Card>
  )
}

export function MyAccount({ page }: { page: DashboardPage }) {
  const user = page.Viewer
  const csrf = page.CSRF
  return (
    <div className="grid items-start gap-4 lg:grid-cols-2">
      <LaptopCard page={page} />
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            <KeyRound className="size-4" aria-hidden="true" />
            <h2 className="text-base">ADB 공개 키</h2>
            <Badge variant={user.HasKey ? "secondary" : "outline"}>{user.HasKey ? "등록됨" : "미등록"}</Badge>
          </CardTitle>
          <CardDescription>
            새 가상 기기(AVD)를 만들 때 Android Studio가 쓰는 <code className="font-mono text-xs">adbkey.pub</code>를 사용합니다. 노트북을 연결하면 자동으로 등록됩니다. 개인 키는 입력하지 마세요.
          </CardDescription>
        </CardHeader>
        <PostForm action="/account/key" csrf={csrf} className="contents">
          <CardContent>
            <PublicKeyField />
          </CardContent>
          <CardFooter className="justify-end">
            <SubmitButton>저장</SubmitButton>
          </CardFooter>
        </PostForm>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle><h2 className="text-base">비밀번호 변경</h2></CardTitle>
          <CardDescription>변경하면 모든 세션이 종료되어 새 비밀번호로 다시 로그인해야 합니다.</CardDescription>
        </CardHeader>
        <PostForm action="/account/password" csrf={csrf} className="contents">
          <CardContent className="grid gap-4">
            <InputField name="current_password" label="현재 비밀번호" type="password" autoComplete="current-password" required />
            <InputField name="password" label="새 비밀번호" type="password" autoComplete="new-password" hint={passwordHelp} required />
          </CardContent>
          <CardFooter className="justify-end">
            <SubmitButton>변경</SubmitButton>
          </CardFooter>
        </PostForm>
      </Card>
    </div>
  )
}
