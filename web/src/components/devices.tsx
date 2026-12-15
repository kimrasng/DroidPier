import { useId, useState } from "react"
import { Monitor, Play, Smartphone, Square, Terminal } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Details, FormCard, InputField, PostForm } from "@/components/shared"
import type { Account, Device } from "@/page"

const unassigned = "__unassigned__"

function OwnerSelect({ id, name, users, defaultValue, allowEmpty, placeholder, describedBy }: {
  id: string
  name: string
  users: Account[]
  defaultValue: string
  allowEmpty: boolean
  placeholder?: string
  describedBy?: string
}) {
  const [value, setValue] = useState(defaultValue || (allowEmpty ? unassigned : ""))
  return (
    <>
      <input type="hidden" name={name} value={value === unassigned ? "" : value} />
      <Select value={value} onValueChange={setValue}>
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

export function DeviceCard({ device, users, csrf, admin }: {
  device: Device
  users: Account[]
  csrf: string
  admin: boolean
}) {
  const ownerId = useId()
  const isAVD = device.Kind === "avd"
  const Icon = isAVD ? Monitor : Smartphone
  const failed = device.Status.includes("실패")
  return (
    <Card className="min-w-0 gap-4">
      <CardHeader className="grid-cols-[minmax(0,1fr)_auto] gap-x-2">
        <div className="flex min-w-0 items-center gap-3">
          <span className="grid size-10 shrink-0 place-items-center rounded-lg bg-muted text-foreground">
            <Icon className="size-5" aria-hidden="true" />
          </span>
          <div className="min-w-0">
            <CardDescription className="mb-1 text-xs">{isAVD ? "가상 기기 · AVD" : "실제 기기"}</CardDescription>
            <CardTitle><h3 className="break-all text-base">{device.Name}</h3></CardTitle>
          </div>
        </div>
        <Badge variant={failed ? "destructive" : "outline"} className="max-w-32 whitespace-normal sm:max-w-none">
          {device.Status}
        </Badge>
      </CardHeader>
      <CardContent className="grid gap-4">
        <dl className="grid grid-cols-2 gap-3 rounded-lg border bg-muted/40 px-3 py-3 text-sm sm:px-4">
          <div><dt className="text-xs text-muted-foreground">할당 사용자</dt><dd className="mt-0.5 break-all font-medium">{device.Owner || "미할당"}</dd></div>
          <div><dt className="text-xs text-muted-foreground">연결 포트</dt><dd className="mt-0.5 font-medium tabular-nums">{device.Port || "—"}</dd></div>
          {!!device.API && <div><dt className="text-xs text-muted-foreground">Android API</dt><dd className="mt-0.5 font-medium tabular-nums">{device.API}</dd></div>}
          {device.IP && <div><dt className="text-xs text-muted-foreground">IP 주소</dt><dd className="mt-0.5 break-all font-medium">{device.IP}</dd></div>}
        </dl>
        {device.Detail && <p className="break-words text-sm text-muted-foreground">{device.Detail}</p>}
        {device.Commands?.length ? (
          <div className="min-w-0 rounded-lg border bg-muted p-3">
            <p className="mb-2 flex items-center gap-2 text-xs font-medium text-muted-foreground">
              <Terminal className="size-4" aria-hidden="true" /> 연결 명령어
            </p>
            {device.Commands.map((command) => (
              <code key={command} className="block py-0.5 font-mono text-xs leading-relaxed wrap-anywhere">{command}</code>
            ))}
          </div>
        ) : null}
        {device.CanAssign && (
          <PostForm action="/devices/assign" csrf={csrf} hidden={{ kind: device.Kind, name: device.Name }} className="grid gap-2">
            <Label htmlFor={ownerId}>사용자 할당</Label>
            <div className="flex items-center gap-2">
              <div className="min-w-0 flex-1">
                <OwnerSelect
                  id={ownerId}
                  name="owner"
                  defaultValue={device.Owner}
                  allowEmpty
                  users={users.filter((user) => !user.Disabled || user.Username === device.Owner)}
                />
              </div>
              <Button type="submit" variant="outline">변경</Button>
            </div>
          </PostForm>
        )}
        {device.CanControl && isAVD && (
          <div className="flex gap-2">
            <PostForm action="/avds/state" csrf={csrf} hidden={{ name: device.Name, action: "start" }}>
              <Button variant="secondary" type="submit"><Play aria-hidden="true" /> 시작</Button>
            </PostForm>
            <PostForm action="/avds/state" csrf={csrf} hidden={{ name: device.Name, action: "stop" }}>
              <Button variant="outline" type="submit"><Square aria-hidden="true" /> 중지</Button>
            </PostForm>
          </div>
        )}
        {admin && !isAVD && (
          <Details title="기기 주소 수정">
            <PhoneForm csrf={csrf} device={device} />
          </Details>
        )}
      </CardContent>
    </Card>
  )
}

function PhoneForm({ csrf, device }: { csrf: string; device?: Device }) {
  const hidden: Record<string, string> = device ? { mode: "update", name: device.Name } : { mode: "create" }
  return (
    <PostForm action="/devices/phone" csrf={csrf} hidden={hidden} className="grid gap-4">
      {!device && <InputField name="name" label="기기 이름" required />}
      <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_7rem]">
        <InputField name="ip" label="IP 주소" defaultValue={device?.IP} spellCheck={false} required />
        <InputField name="port" label="연결 포트" type="number" min={1} max={65535} defaultValue={device?.Port} required />
      </div>
      <Button type="submit" className="justify-self-start">{device ? "주소 저장" : "기기 등록"}</Button>
    </PostForm>
  )
}

export function AddDevices({ csrf, users, busy }: { csrf: string; users: Account[]; busy: boolean }) {
  return (
    <div className="grid items-start gap-4 lg:grid-cols-2">
      <FormCard title="실제 기기 등록" description="무선 디버깅 화면의 주소와 연결 포트를 입력하세요.">
        <PhoneForm csrf={csrf} />
      </FormCard>
      <FormCard title="AVD 생성" description="이미지 API 레벨과 기기를 받을 사용자를 선택합니다.">
        <PostForm action="/avds/create" csrf={csrf} className="grid gap-4">
          <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_7rem]">
            <InputField name="name" label="AVD 이름" required />
            <InputField name="api" label="Android API" type="number" min={21} max={100} defaultValue={35} required />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="avd-owner">할당 사용자</Label>
            <OwnerSelect
              id="avd-owner"
              name="owner"
              defaultValue=""
              allowEmpty={false}
              placeholder="사용자 선택"
              describedBy="avd-owner-hint"
              users={users.filter((user) => !user.Disabled && user.HasKey)}
            />
            <p id="avd-owner-hint" className="text-xs text-muted-foreground">공개 키가 등록된 활성 사용자만 선택할 수 있습니다.</p>
          </div>
          <Button type="submit" disabled={busy} className="justify-self-start">AVD 생성</Button>
        </PostForm>
      </FormCard>
    </div>
  )
}
