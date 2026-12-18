import { useId, useMemo, useState } from "react"
import {
  KeyRound, LayoutGrid, List, Monitor, MoreHorizontal, Pencil, Play, Plus, Search, ServerOff, ShieldAlert, Smartphone, Square, Terminal, UserRound,
} from "lucide-react"
import { Avatar, AvatarFallback } from "@/components/ui/avatar"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card } from "@/components/ui/card"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { ConfirmSubmit, CopyLine, EmptyState, InputField, Message, PagePanel, PostForm, StatusDot, SubmitButton, initials, statusTone } from "@/components/shared"
import { cn } from "@/lib/utils"
import type { Account, DashboardPage, Device } from "@/page"

const unassigned = "__unassigned__"

const imageLabels: Record<string, string> = {
  google_apis: "Google APIs",
  google_apis_playstore: "Google Play",
}

const keyMismatch = "처음 부팅할 때 등록된 다른 ADB 키만 허용합니다. 할당된 사용자의 노트북은 unauthorized로 표시되며, 키를 바꾸려면 데이터를 초기화해야 합니다."

const insecureImage = "Google APIs 이미지는 ADB 키 인증을 강제하지 않습니다. 서버의 ADB 포트에 닿는 누구나 접속할 수 있습니다."

const manualHint = "노트북 연결을 마쳤다면 자동으로 연결됩니다. 아래 명령은 서버 SSH 계정으로 직접 연결할 때 개발 PC의 터미널에서 순서대로 실행합니다."

const commandLabels: Record<Device["Kind"], string[]> = {
  avd: ["1. 프로필 등록 (처음 한 번)", "2. 연결"],
  phone: ["1. 프로필 등록 (처음 한 번)", "2. 페어링하며 연결 (처음 한 번)", "3. 이후 연결"],
}

function isRunning(status: string) {
  return status.includes("실행 중") || status.includes("시작 중")
}

function address(device: Device) {
  if (device.IP) return `${device.IP}:${device.Port}`
  return device.Port ? `127.0.0.1:${device.Port}` : "—"
}

function OwnerSelect({ id, name, users, value, onChange, placeholder, describedBy, allowEmpty }: {
  id: string
  name: string
  users: Account[]
  value: string
  onChange: (value: string) => void
  placeholder?: string
  describedBy?: string
  allowEmpty: boolean
}) {
  return (
    <>
      <input type="hidden" name={name} value={value === unassigned ? "" : value} />
      <Select value={value} onValueChange={onChange}>
        <SelectTrigger id={id} className="w-full min-w-0" aria-describedby={describedBy}>
          <SelectValue placeholder={placeholder} />
        </SelectTrigger>
        <SelectContent>
          {allowEmpty && <SelectItem value={unassigned}>미할당</SelectItem>}
          {users.map((user) => (
            <SelectItem key={user.Username} value={user.Username}>
              {user.DisplayName === user.Username ? user.Username : `${user.DisplayName} (${user.Username})`}
              {user.Disabled ? " · 비활성" : ""}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </>
  )
}

function AssignForm({ device, users, csrf, compact }: { device: Device; users: Account[]; csrf: string; compact?: boolean }) {
  const id = useId()
  const initial = device.Owner || unassigned
  const [value, setValue] = useState(initial)
  return (
    <PostForm action="/devices/assign" csrf={csrf} hidden={{ kind: device.Kind, name: device.Name }} className="grid gap-2">
      {compact ? <Label htmlFor={id} className="sr-only">{device.Name} 할당 사용자</Label> : <Label htmlFor={id}>할당 사용자</Label>}
      {!compact && device.Kind === "avd" && device.Image !== "google_apis" && (
        <p className="text-xs text-muted-foreground">AVD는 처음 부팅할 때 등록된 ADB 키 하나만 허용합니다. 다른 사용자에게 넘기면 키 교체(데이터 초기화)가 필요할 수 있습니다.</p>
      )}
      <div className="flex items-center gap-2">
        <div className="min-w-0 flex-1">
          <OwnerSelect
            id={id}
            name="owner"
            allowEmpty
            value={value}
            onChange={setValue}
            users={users.filter((user) => !user.Disabled || user.Username === device.Owner)}
          />
        </div>
        <SubmitButton variant="outline" disabled={value === initial}>저장</SubmitButton>
      </div>
    </PostForm>
  )
}

function PhoneFields({ device }: { device?: Device }) {
  return (
    <>
      {!device && <InputField name="name" label="기기 이름" placeholder="예: pixel-8" autoComplete="off" required />}
      <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_8rem]">
        <InputField name="ip" label="IP 주소" placeholder="192.168.0.10" defaultValue={device?.IP} spellCheck={false} required />
        <InputField name="port" label="연결 포트" type="number" min={1} max={65535} defaultValue={device?.Port} required />
      </div>
      <p className="-mt-2 text-xs text-muted-foreground">휴대폰의 무선 디버깅 화면에 표시된 IP 주소와 포트입니다. 페어링 포트가 아닙니다.</p>
    </>
  )
}


type ActionDialog = "connect" | "assign" | "edit" | "stop" | "rekey" | null

// DeviceActions collects every per-device action in a single menu.
function DeviceActions({ device, users, csrf, admin, compact }: { device: Device; users: Account[]; csrf: string; admin: boolean; compact?: boolean }) {
  const [dialog, setDialog] = useState<ActionDialog>(null)
  const startForm = useId()
  const stopForm = useId()
  const rekeyForm = useId()
  const close = (open: boolean) => { if (!open) setDialog(null) }
  const isAVD = device.Kind === "avd"
  const running = isRunning(device.Status)
  const hasCommands = !!device.Commands?.length
  if (!hasCommands && !device.CanAssign && !device.CanControl && !(admin && !isAVD) && !device.CanRekey) return null
  return (
    <>
      {device.CanControl && isAVD && (
        <>
          <PostForm id={startForm} action="/avds/state" csrf={csrf} hidden={{ name: device.Name, action: "start" }}>{null}</PostForm>
          <PostForm id={stopForm} action="/avds/state" csrf={csrf} hidden={{ name: device.Name, action: "stop" }}>{null}</PostForm>
        </>
      )}
      {device.CanRekey && <PostForm id={rekeyForm} action="/avds/rekey" csrf={csrf} hidden={{ name: device.Name }}>{null}</PostForm>}
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button type="button" variant="ghost" size="icon" className={cn("size-8 text-muted-foreground", compact && "size-7")} aria-label={`${device.Name} 작업`}>
            <MoreHorizontal aria-hidden="true" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-52">
          <DropdownMenuLabel className="truncate text-xs font-normal text-muted-foreground">{device.Name}</DropdownMenuLabel>
          {hasCommands && <DropdownMenuItem onSelect={() => setDialog("connect")}><Terminal aria-hidden="true" /> 수동 연결 방법</DropdownMenuItem>}
          {device.CanAssign && <DropdownMenuItem onSelect={() => setDialog("assign")}><UserRound aria-hidden="true" /> 할당 변경</DropdownMenuItem>}
          {admin && !isAVD && <DropdownMenuItem onSelect={() => setDialog("edit")}><Pencil aria-hidden="true" /> 주소 수정</DropdownMenuItem>}
          {device.CanControl && isAVD && (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuItem disabled={running} onSelect={() => (document.getElementById(startForm) as HTMLFormElement | null)?.requestSubmit()}>
                <Play aria-hidden="true" /> 시작
              </DropdownMenuItem>
              <DropdownMenuItem disabled={!running} onSelect={() => setDialog("stop")}><Square aria-hidden="true" /> 중지</DropdownMenuItem>
            </>
          )}
          {device.CanRekey && (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuItem variant="destructive" onSelect={() => setDialog("rekey")}><KeyRound aria-hidden="true" /> 키 교체 (데이터 초기화)</DropdownMenuItem>
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
      <Dialog open={dialog === "connect"} onOpenChange={close}>
        <DialogContent className="sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>{device.Name} 수동 연결</DialogTitle>
            <DialogDescription>{manualHint}</DialogDescription>
          </DialogHeader>
          <div className="grid gap-4">
            {device.Commands?.map((command, index) => (
              <CopyLine key={command} label={commandLabels[device.Kind][index]} text={command} />
            ))}
          </div>
        </DialogContent>
      </Dialog>
      <Dialog open={dialog === "assign"} onOpenChange={close}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{device.Name} 할당 변경</DialogTitle>
            <DialogDescription>할당된 사용자만 이 기기를 보고, 설치 명령으로 연결한 노트북에서 포워딩할 수 있습니다.</DialogDescription>
          </DialogHeader>
          <AssignForm device={device} users={users} csrf={csrf} />
        </DialogContent>
      </Dialog>
      {admin && !isAVD && (
        <Dialog open={dialog === "edit"} onOpenChange={close}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{device.Name} 주소 수정</DialogTitle>
              <DialogDescription>무선 디버깅 포트는 기기를 다시 켜면 바뀔 수 있습니다.</DialogDescription>
            </DialogHeader>
            <PostForm action="/devices/phone" csrf={csrf} hidden={{ mode: "update", name: device.Name }} className="grid gap-4">
              <PhoneFields device={device} />
              <SubmitButton className="justify-self-end">저장</SubmitButton>
            </PostForm>
          </DialogContent>
        </Dialog>
      )}
      {device.CanControl && isAVD && (
        <ConfirmSubmit
          formId={stopForm}
          open={dialog === "stop"}
          onOpenChange={close}
          title={`${device.Name}을(를) 중지할까요?`}
          description="실행 중인 앱과 연결이 종료됩니다. 빠른 부팅 스냅샷을 저장하고 AVD의 데이터는 유지됩니다."
          confirmLabel="중지"
        />
      )}
      {device.CanRekey && (
        <ConfirmSubmit
          formId={rekeyForm}
          open={dialog === "rekey"}
          onOpenChange={close}
          title={`${device.Name}의 데이터를 초기화하고 키를 교체할까요?`}
          description={`앱, 설정과 빠른 부팅 스냅샷이 모두 삭제되고, 다음 부팅부터 ${device.Owner}의 ADB 공개 키만 허용합니다. 되돌릴 수 없습니다.`}
          confirmLabel="초기화 후 키 교체"
          destructive
        />
      )}
    </>
  )
}

function KindBadge({ device }: { device: Device }) {
  return <Badge variant="outline" className="h-5 rounded-md px-1.5 text-[11px] font-medium text-muted-foreground">{device.Kind === "avd" ? "AVD" : "실기기"}</Badge>
}

function DeviceIcon({ device, className }: { device: Device; className?: string }) {
  const Icon = device.Kind === "avd" ? Monitor : Smartphone
  return (
    <span className={cn("grid size-9 shrink-0 place-items-center rounded-md border bg-muted/40 text-muted-foreground", className)}>
      <Icon className="size-4" aria-hidden="true" />
    </span>
  )
}

function Owner({ name, users }: { name: string; users: Account[] }) {
  if (!name) return <span className="text-muted-foreground">미할당</span>
  const user = users.find((u) => u.Username === name)
  const label = user?.DisplayName ?? name
  return (
    <span className="flex min-w-0 items-center gap-1.5">
      <Avatar className="size-5 rounded-md">
        <AvatarFallback className="rounded-md text-[10px]">{initials(label)}</AvatarFallback>
      </Avatar>
      <span className="truncate">{label}</span>
    </span>
  )
}

function Warnings({ device }: { device: Device }) {
  if (device.Image !== "google_apis" && !device.KeyMismatch && !(device.Detail && device.Kind === "avd")) return null
  return (
    <div className="grid gap-2 px-4 pb-4">
      {device.Detail && device.Kind === "avd" && <p className="text-xs leading-relaxed text-muted-foreground">{device.Detail}</p>}
      {device.Image === "google_apis" && (
        <p className="flex gap-2 rounded-md border border-amber-500/30 bg-amber-500/10 px-2.5 py-2 text-xs leading-relaxed text-amber-700 dark:text-amber-300">
          <ShieldAlert className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />{insecureImage}
        </p>
      )}
      {device.KeyMismatch && (
        <p className="flex gap-2 rounded-md border border-red-500/30 bg-red-500/10 px-2.5 py-2 text-xs leading-relaxed text-red-700 dark:text-red-300">
          <KeyRound className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />{keyMismatch}
        </p>
      )}
    </div>
  )
}

function DeviceCard({ device, users, csrf, admin }: { device: Device; users: Account[]; csrf: string; admin: boolean }) {
  const rows: [string, React.ReactNode][] = [
    ["주소", <span key="a" className="font-mono">{address(device)}</span>],
    ["사용자", <Owner key="o" name={device.Owner} users={users} />],
  ]
  if (device.API || device.Image) rows.push(["이미지", <span key="i">{[device.Image && (imageLabels[device.Image] ?? device.Image), device.API && `API ${device.API}`].filter(Boolean).join(" · ")}</span>])
  return (
    <Card className="group min-w-0 gap-0 py-0 shadow-none transition-colors hover:bg-muted/30">
      <div className="flex items-start gap-3 p-4">
        <DeviceIcon device={device} />
        <div className="min-w-0 flex-1">
          <div className="flex min-w-0 items-center gap-2">
            <h3 className="truncate text-sm font-semibold" title={device.Name}>{device.Name}</h3>
            <KindBadge device={device} />
          </div>
          <StatusDot status={device.Status} className="mt-1.5" />
        </div>
        <DeviceActions device={device} users={users} csrf={csrf} admin={admin} />
      </div>
      <dl className="grid gap-2 border-t px-4 py-3 text-xs">
        {rows.map(([term, detail]) => (
          <div key={term} className="grid grid-cols-[4rem_minmax(0,1fr)] items-center gap-2">
            <dt className="text-muted-foreground">{term}</dt>
            <dd className="min-w-0 truncate">{detail}</dd>
          </div>
        ))}
      </dl>
      <Warnings device={device} />
    </Card>
  )
}

function DeviceTable({ devices, users, csrf, admin }: { devices: Device[]; users: Account[]; csrf: string; admin: boolean }) {
  return (
    <div className="overflow-hidden rounded-lg border">
      <Table>
        <TableHeader>
          <TableRow className="bg-muted/30 hover:bg-muted/30">
            <TableHead className="pl-4">기기</TableHead>
            <TableHead>상태</TableHead>
            <TableHead>주소</TableHead>
            <TableHead className="hidden lg:table-cell">사용자</TableHead>
            <TableHead className="w-12"><span className="sr-only">작업</span></TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {devices.map((device) => (
            <TableRow key={`${device.Kind}:${device.Name}`}>
              <TableCell className="max-w-80 pl-4">
                <div className="flex min-w-0 items-center gap-3">
                  <DeviceIcon device={device} className="size-8" />
                  <div className="min-w-0">
                    <div className="flex min-w-0 items-center gap-2">
                      <span className="truncate font-medium" title={device.Name}>{device.Name}</span>
                      <KindBadge device={device} />
                    </div>
                    {(device.API || device.Image) && (
                      <div className="truncate text-xs text-muted-foreground">
                        {[device.Image && (imageLabels[device.Image] ?? device.Image), device.API && `API ${device.API}`].filter(Boolean).join(" · ")}
                      </div>
                    )}
                  </div>
                </div>
              </TableCell>
              <TableCell>
                <StatusDot status={device.Status} />
                {(device.KeyMismatch || device.Image === "google_apis") && (
                  <span className="mt-1 block text-xs text-amber-600 dark:text-amber-400">{device.KeyMismatch ? "ADB 키 불일치" : "ADB 키 인증 없음"}</span>
                )}
              </TableCell>
              <TableCell className="font-mono text-xs">{address(device)}</TableCell>
              <TableCell className="hidden text-sm lg:table-cell"><Owner name={device.Owner} users={users} /></TableCell>
              <TableCell className="pr-3 text-right">
                <DeviceActions device={device} users={users} csrf={csrf} admin={admin} compact />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

type Layout = "grid" | "table"
const layoutKey = "droidpier:devices-layout"

function LayoutToggle({ value, onChange }: { value: Layout; onChange: (value: Layout) => void }) {
  const options: { id: Layout; icon: typeof LayoutGrid; label: string }[] = [
    { id: "grid", icon: LayoutGrid, label: "카드 보기" },
    { id: "table", icon: List, label: "표 보기" },
  ]
  return (
    <div className="hidden h-9 items-center rounded-md border p-0.5 sm:flex" role="group" aria-label="보기 방식">
      {options.map(({ id, icon: Icon, label }) => (
        <Button key={id} type="button" variant="ghost" size="icon" aria-label={label} aria-pressed={value === id}
          className={cn("size-7 text-muted-foreground", value === id && "bg-muted text-foreground")} onClick={() => onChange(id)}>
          <Icon aria-hidden="true" />
        </Button>
      ))}
    </div>
  )
}

export function DevicesPanel({ page }: { page: DashboardPage }) {
  const viewer = page.Viewer
  const devices = page.Devices ?? []
  const users = page.Users ?? []
  const [query, setQuery] = useState("")
  const [layout, setLayout] = useState<Layout>(() => (window.localStorage.getItem(layoutKey) === "table" ? "table" : "grid"))
  const changeLayout = (value: Layout) => {
    setLayout(value)
    window.localStorage.setItem(layoutKey, value)
  }
  const shown = useMemo(() => {
    const q = query.trim().toLowerCase()
    if (!q) return devices
    return devices.filter((d) => [d.Name, d.IP, d.Owner, String(d.Port)].some((v) => v?.toLowerCase().includes(q)))
  }, [devices, query])
  const counts = { running: devices.filter((d) => statusTone(d.Status) === "running").length, total: devices.length }
  const add = <AddDeviceDialog csrf={page.CSRF} users={users} busy={page.JobBusy} avdUnavailable={!!page.HostError} />
  return (
    <PagePanel
      icon={<Smartphone aria-hidden="true" />}
      title="기기"
      description={viewer.Admin ? "등록된 AVD와 실제 기기의 상태를 확인하고 사용자에게 할당합니다." : "내게 할당된 기기입니다. 노트북을 연결하면 자동으로 연결됩니다."}
      actions={viewer.Admin ? add : undefined}
    >
      {page.HostError && viewer.Admin && (
        <div className="flex items-start gap-3 rounded-lg border bg-muted/30 px-4 py-3 text-sm">
          <ServerOff className="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
          <div className="min-w-0">
            <p className="font-medium">이 호스트에서는 AVD를 관리할 수 없습니다</p>
            <p className="mt-0.5 text-muted-foreground">{page.HostError}</p>
          </div>
        </div>
      )}
      {page.JobBusy && viewer.Admin && (
        <Message kind="info" title="AVD를 만드는 중입니다">SDK를 내려받느라 몇 분 걸릴 수 있습니다. 새로고침하면 진행 상황을 확인할 수 있습니다.</Message>
      )}
      {!viewer.HasKey && (
        <div className="flex flex-wrap items-center gap-3 rounded-lg border border-amber-500/30 bg-amber-500/5 px-4 py-3 text-sm">
          <p className="min-w-0 flex-1"><span className="font-medium">노트북이 아직 연결되지 않았습니다.</span> <span className="text-muted-foreground">설치 명령 한 줄로 연결하고 ADB 공개 키를 등록하세요.</span></p>
          <Button asChild size="sm" variant="outline"><a href="#welcome">노트북 연결</a></Button>
        </div>
      )}
      {devices.length > 0 ? (
        <>
          <div className="flex flex-wrap items-center gap-2">
            <div className="relative min-w-0 flex-1 sm:max-w-xs">
              <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
              <Input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="이름, 주소, 사용자 검색" aria-label="기기 검색" className="h-9 pl-9" />
            </div>
            <p className="text-xs text-muted-foreground tabular-nums">전체 {counts.total}대 · 실행 중 {counts.running}대</p>
            <div className="ml-auto"><LayoutToggle value={layout} onChange={changeLayout} /></div>
          </div>
          {shown.length === 0 ? (
            <p className="py-10 text-center text-sm text-muted-foreground">검색 결과가 없습니다.</p>
          ) : layout === "table" ? (
            <div className="hidden sm:block"><DeviceTable devices={shown} users={users} csrf={page.CSRF} admin={viewer.Admin} /></div>
          ) : null}
          {shown.length > 0 && (
            <div className={cn("grid grid-cols-[repeat(auto-fill,minmax(min(100%,18rem),1fr))] items-start gap-3", layout === "table" && "sm:hidden")}>
              {shown.map((device) => (
                <DeviceCard key={`${device.Kind}:${device.Name}`} device={device} users={users} csrf={page.CSRF} admin={viewer.Admin} />
              ))}
            </div>
          )}
          {viewer.Admin && (
            <p className="text-xs leading-relaxed text-muted-foreground">
              {page.Forwarding
                ? "설치 명령으로 연결한 노트북은 할당된 기기로만 SSH 포워딩이 허용되고, 할당을 바꾸면 바로 반영됩니다. 서버의 기존 SSH 계정 권한은 바뀌지 않습니다."
                : "웹에서 할당해도 SSH·ADB 접근 권한은 바뀌지 않습니다. 화면에 표시되는 기기만 달라집니다."}
            </p>
          )}
        </>
      ) : (
        <EmptyState icon={<Smartphone aria-hidden="true" />} title={viewer.Admin ? "아직 등록된 기기가 없습니다" : "할당된 기기가 없습니다"}>
          {viewer.Admin ? (
            <>
              <p>실제 기기를 등록하거나 AVD를 만들어 사용자에게 할당하세요.</p>
              {add}
            </>
          ) : (
            <p>관리자가 기기를 할당하면 여기에 표시되고, 연결한 노트북에서 자동으로 연결됩니다.</p>
          )}
        </EmptyState>
      )}
    </PagePanel>
  )
}

export function AddDeviceDialog({ csrf, users, busy, avdUnavailable }: {
  csrf: string
  users: Account[]
  busy: boolean
  avdUnavailable: boolean
}) {
  const [owner, setOwner] = useState("")
  const [image, setImage] = useState("google_apis_playstore")
  const candidates = users.filter((user) => !user.Disabled && user.HasKey)
  return (
    <Dialog>
      <DialogTrigger asChild>
        <Button size="sm" className="h-9"><Plus aria-hidden="true" /> 기기 추가</Button>
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>기기 추가</DialogTitle>
          <DialogDescription>실제 기기를 등록하거나 새 가상 기기를 만듭니다.</DialogDescription>
        </DialogHeader>
        <Tabs defaultValue="phone" className="gap-4">
          <TabsList className="w-full">
            <TabsTrigger value="phone">실제 기기</TabsTrigger>
            <TabsTrigger value="avd" disabled={avdUnavailable}>가상 기기 (AVD)</TabsTrigger>
          </TabsList>
          <TabsContent value="phone">
            <PostForm action="/devices/phone" csrf={csrf} hidden={{ mode: "create" }} className="grid gap-4">
              <PhoneFields />
              <SubmitButton className="justify-self-end">기기 등록</SubmitButton>
            </PostForm>
          </TabsContent>
          <TabsContent value="avd">
            <PostForm action="/avds/create" csrf={csrf} className="grid gap-4">
              <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_8rem]">
                <InputField name="name" label="AVD 이름" placeholder="예: dev35" autoComplete="off" required />
                <InputField name="api" label="Android API" type="number" min={21} max={100} defaultValue={35} required />
              </div>
              <div className="grid gap-2">
                <Label htmlFor="avd-image">시스템 이미지</Label>
                <input type="hidden" name="image" value={image} />
                <Select value={image} onValueChange={setImage}>
                  <SelectTrigger id="avd-image" className="w-full min-w-0" aria-describedby="avd-image-hint">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="google_apis_playstore">Google Play (권장)</SelectItem>
                    <SelectItem value="google_apis">Google APIs (ADB 키 인증 없음)</SelectItem>
                  </SelectContent>
                </Select>
                <p id="avd-image-hint" className={image === "google_apis" ? "text-xs text-destructive" : "text-xs text-muted-foreground"}>
                  {image === "google_apis"
                    ? "userdebug 빌드라 등록한 공개 키와 관계없이 모든 ADB 키를 허용합니다. 서버의 루프백 포트 제한만 보호합니다."
                    : "user 빌드라 사용자의 ADB 공개 키로만 접속할 수 있습니다. AVD 하나에는 키 하나만 등록됩니다."}
                </p>
              </div>
              <div className="grid gap-2">
                <Label htmlFor="avd-owner">사용할 사람</Label>
                <OwnerSelect
                  id="avd-owner"
                  name="owner"
                  allowEmpty={false}
                  value={owner}
                  onChange={setOwner}
                  placeholder={candidates.length ? "사용자 선택" : "선택할 수 있는 사용자가 없습니다"}
                  describedBy="avd-owner-hint"
                  users={candidates}
                />
                <p id="avd-owner-hint" className="text-xs text-muted-foreground">
                  ADB 공개 키를 등록한 활성 사용자만 선택할 수 있습니다. 처음 만들 때 SDK를 내려받느라 몇 분 걸릴 수 있습니다.
                </p>
              </div>
              <SubmitButton disabled={busy || !owner} className="justify-self-end">AVD 만들기</SubmitButton>
            </PostForm>
          </TabsContent>
        </Tabs>
      </DialogContent>
    </Dialog>
  )
}

