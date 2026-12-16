import { useId, useState, type ReactNode } from "react"
import { Monitor, Pencil, Play, Plus, Smartphone, Square, Terminal } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { ConfirmSubmit, CopyLine, Disclosure, EmptyState, InputField, PostForm, SubmitButton } from "@/components/shared"
import type { Account, Device } from "@/page"

const unassigned = "__unassigned__"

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

const manualHint = "내 계정에서 노트북을 연결했다면 자동으로 연결됩니다. 아래 명령은 서버 SSH 계정으로 직접 연결할 때 개발 PC의 터미널에서 순서대로 실행합니다."

const commandLabels: Record<Device["Kind"], string[]> = {
  avd: ["1. 프로필 등록 (처음 한 번)", "2. 연결"],
  phone: ["1. 프로필 등록 (처음 한 번)", "2. 페어링하며 연결 (처음 한 번)", "3. 이후 연결"],
}

function isRunning(status: string) {
  return status.includes("실행 중") || status.includes("시작 중")
}

function AssignForm({ device, users, csrf, compact }: { device: Device; users: Account[]; csrf: string; compact?: boolean }) {
  const id = useId()
  const initial = device.Owner || unassigned
  const [value, setValue] = useState(initial)
  return (
    <PostForm action="/devices/assign" csrf={csrf} hidden={{ kind: device.Kind, name: device.Name }} className="grid gap-2">
      {compact ? <Label htmlFor={id} className="sr-only">{device.Name} 할당 사용자</Label> : <Label htmlFor={id}>할당 사용자</Label>}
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

function AvdControls({ device, csrf }: { device: Device; csrf: string }) {
  const running = isRunning(device.Status)
  const stopId = useId()
  return (
    <>
      <PostForm action="/avds/state" csrf={csrf} hidden={{ name: device.Name, action: "start" }}>
        <SubmitButton variant="secondary" size="sm" disabled={running}><Play aria-hidden="true" /> 시작</SubmitButton>
      </PostForm>
      <PostForm id={stopId} action="/avds/state" csrf={csrf} hidden={{ name: device.Name, action: "stop" }}>
        <ConfirmSubmit
          formId={stopId}
          title={`${device.Name}을(를) 중지할까요?`}
          description="실행 중인 앱과 연결이 종료됩니다. AVD의 데이터는 유지됩니다."
          confirmLabel="중지"
          trigger={<Button type="button" variant="outline" size="sm" disabled={!running}><Square aria-hidden="true" /> 중지</Button>}
        />
      </PostForm>
    </>
  )
}

function ConnectDialog({ device }: { device: Device }) {
  return (
    <Dialog>
      <DialogTrigger asChild>
        <Button type="button" variant="outline" size="sm"><Terminal aria-hidden="true" /> 연결 방법</Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{device.Name} 연결 방법</DialogTitle>
          <DialogDescription>{manualHint}</DialogDescription>
        </DialogHeader>
        <div className="grid gap-4">
          {device.Commands?.map((command, index) => (
            <CopyLine key={command} label={commandLabels[device.Kind][index]} text={command} />
          ))}
        </div>
      </DialogContent>
    </Dialog>
  )
}

export function DeviceCard({ device, users, csrf, admin }: {
  device: Device
  users: Account[]
  csrf: string
  admin: boolean
}) {
  const isAVD = device.Kind === "avd"
  const Icon = isAVD ? Monitor : Smartphone
  const failed = device.Status.includes("실패")
  const running = isRunning(device.Status)
  const rows: [string, ReactNode][] = [
    ["사용자", device.Owner || <span className="text-muted-foreground">미할당</span>],
    ["포트", device.Port ? <span className="tabular-nums">{device.Port}</span> : "—"],
  ]
  if (device.IP) rows.push(["IP 주소", device.IP])
  if (device.API) rows.push(["Android API", <span key="api" className="tabular-nums">{device.API}</span>])
  return (
    <Card className="min-w-0 gap-4">
      <CardHeader className="grid-cols-[minmax(0,1fr)_auto] gap-x-2">
        <div className="flex min-w-0 items-center gap-3">
          <span className="grid size-10 shrink-0 place-items-center rounded-lg bg-muted">
            <Icon className="size-5" aria-hidden="true" />
          </span>
          <div className="min-w-0">
            <CardTitle><h2 className="break-all text-base">{device.Name}</h2></CardTitle>
            <CardDescription className="mt-0.5">{isAVD ? "가상 기기 (AVD)" : "실제 기기"}</CardDescription>
          </div>
        </div>
        <Badge variant={failed ? "destructive" : running ? "default" : "outline"} className="whitespace-normal">
          {device.Status}
        </Badge>
      </CardHeader>
      <CardContent className="grid gap-4">
        <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-sm">
          {rows.map(([term, detail]) => (
            <div key={term} className="col-span-2 grid grid-cols-subgrid">
              <dt className="text-muted-foreground">{term}</dt>
              <dd className="min-w-0 break-all font-medium">{detail}</dd>
            </div>
          ))}
        </dl>
        {device.Detail && isAVD && <p className="text-sm text-muted-foreground">{device.Detail}</p>}
        {device.Commands?.length ? (
          <Disclosure title="연결 방법" defaultOpen={!admin}>
            <p className="text-xs text-muted-foreground">{manualHint}</p>
            {device.Commands.map((command, index) => (
              <CopyLine key={command} label={commandLabels[device.Kind][index]} text={command} />
            ))}
          </Disclosure>
        ) : (
          admin && <p className="text-sm text-muted-foreground">사용자에게 할당하면 연결 방법이 표시됩니다.</p>
        )}
        {device.CanAssign && <AssignForm device={device} users={users} csrf={csrf} />}
      </CardContent>
      {((device.CanControl && isAVD) || (admin && !isAVD)) && (
        <CardFooter className="flex flex-wrap gap-2">
          {device.CanControl && isAVD && <AvdControls device={device} csrf={csrf} />}
          {admin && !isAVD && <EditPhoneDialog device={device} csrf={csrf} />}
        </CardFooter>
      )}
    </Card>
  )
}

function connectionInfo(device: Device) {
  const parts: string[] = []
  if (device.IP) parts.push(`${device.IP}:${device.Port}`)
  else if (device.Port) parts.push(`포트 ${device.Port}`)
  if (device.API) parts.push(`API ${device.API}`)
  return parts.join(" · ") || "—"
}

function DeviceRow({ device, users, csrf, admin }: { device: Device; users: Account[]; csrf: string; admin: boolean }) {
  const isAVD = device.Kind === "avd"
  const Icon = isAVD ? Monitor : Smartphone
  const failed = device.Status.includes("실패")
  const running = isRunning(device.Status)
  return (
    <TableRow>
      <TableCell className="max-w-72 whitespace-normal">
        <div className="flex items-center gap-3">
          <span className="grid size-9 shrink-0 place-items-center rounded-lg bg-muted">
            <Icon className="size-4" aria-hidden="true" />
          </span>
          <div className="min-w-0">
            <div className="break-all font-medium">{device.Name}</div>
            <div className="text-xs text-muted-foreground">{isAVD ? "가상 기기 (AVD)" : "실제 기기"}</div>
          </div>
        </div>
        {device.Detail && device.Kind === "avd" && <p className="mt-2 text-xs text-muted-foreground">{device.Detail}</p>}
      </TableCell>
      <TableCell>
        <Badge variant={failed ? "destructive" : running ? "default" : "outline"} className="whitespace-normal">{device.Status}</Badge>
      </TableCell>
      <TableCell className="tabular-nums text-muted-foreground">{connectionInfo(device)}</TableCell>
      {admin && (
        <TableCell className="min-w-64">
          {device.CanAssign ? <AssignForm device={device} users={users} csrf={csrf} compact /> : device.Owner || "—"}
        </TableCell>
      )}
      <TableCell>
        <div className="flex flex-wrap justify-end gap-2">
          {device.Commands?.length ? <ConnectDialog device={device} /> : null}
          {device.CanControl && isAVD && <AvdControls device={device} csrf={csrf} />}
          {admin && !isAVD && <EditPhoneDialog device={device} csrf={csrf} />}
        </div>
      </TableCell>
    </TableRow>
  )
}

export function DeviceTable({ devices, users, csrf, admin }: { devices: Device[]; users: Account[]; csrf: string; admin: boolean }) {
  return (
    <div className="rounded-lg border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>기기</TableHead>
            <TableHead>상태</TableHead>
            <TableHead>연결 정보</TableHead>
            {admin && <TableHead>할당 사용자</TableHead>}
            <TableHead className="text-right">작업</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {devices.map((device) => (
            <DeviceRow key={`${device.Kind}:${device.Name}`} device={device} users={users} csrf={csrf} admin={admin} />
          ))}
        </TableBody>
      </Table>
    </div>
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

function EditPhoneDialog({ device, csrf }: { device: Device; csrf: string }) {
  return (
    <Dialog>
      <DialogTrigger asChild>
        <Button type="button" variant="outline" size="sm"><Pencil aria-hidden="true" /> 주소 수정</Button>
      </DialogTrigger>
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
  )
}

export function AddDeviceDialog({ csrf, users, busy, avdUnavailable }: {
  csrf: string
  users: Account[]
  busy: boolean
  avdUnavailable: boolean
}) {
  const [owner, setOwner] = useState("")
  const candidates = users.filter((user) => !user.Disabled && user.HasKey)
  return (
    <Dialog>
      <DialogTrigger asChild>
        <Button><Plus aria-hidden="true" /> 기기 추가</Button>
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

export function DevicesEmpty({ admin, action }: { admin: boolean; action: ReactNode }) {
  return (
    <EmptyState icon={<Smartphone className="size-5" aria-hidden="true" />} title="표시할 기기가 없습니다">
      {admin ? (
        <>
          <p>실제 기기를 등록하거나 AVD를 만들어 사용자에게 할당하세요.</p>
          {action}
        </>
      ) : (
        <p>기기를 할당받으려면 관리자에게 요청하세요.</p>
      )}
    </EmptyState>
  )
}
