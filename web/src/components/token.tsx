import { useId, useState } from "react"
import { ChevronDown, Eye, EyeOff, Link2Off } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Textarea } from "@/components/ui/textarea"
import { AuthCard, AuthLayout } from "@/components/auth"
import { InputField, Message, PostForm, SubmitButton, formatTime } from "@/components/shared"
import { cn } from "@/lib/utils"
import type { TokenPage } from "@/page"

const usernamePattern = /^[a-z0-9][a-z0-9-]{0,31}$/
const bytes = (value: string) => new TextEncoder().encode(value).length

// PasswordFields keeps the existing password/password_confirm form fields and
// shows a single inline message only when something is wrong.
function PasswordFields({ label }: { label: string }) {
  const id = useId()
  const [password, setPassword] = useState("")
  const [confirm, setConfirm] = useState("")
  const [visible, setVisible] = useState(false)
  const size = bytes(password)
  const problem = password && size < 12 ? "12바이트 이상 입력하세요."
    : size > 72 ? "72바이트 이하로 입력하세요."
    : confirm && confirm !== password ? "비밀번호가 일치하지 않습니다."
    : ""
  const type = visible ? "text" : "password"
  return (
    <>
      <div className="grid gap-2">
        <Label htmlFor={`${id}-password`}>{label}</Label>
        <div className="relative">
          <Input id={`${id}-password`} name="password" type={type} autoComplete="new-password" required value={password}
            onChange={(event) => setPassword(event.target.value)} aria-describedby={`${id}-problem`} className="pr-10"
            placeholder="12자 이상" />
          <Button type="button" variant="ghost" size="icon" className="absolute top-1/2 right-1 size-7 -translate-y-1/2 text-muted-foreground"
            onClick={() => setVisible(!visible)} aria-label={visible ? "비밀번호 숨기기" : "비밀번호 보기"} aria-pressed={visible}>
            {visible ? <EyeOff aria-hidden="true" /> : <Eye aria-hidden="true" />}
          </Button>
        </div>
      </div>
      <div className="grid gap-2">
        <Label htmlFor={`${id}-confirm`}>비밀번호 확인</Label>
        <Input id={`${id}-confirm`} name="password_confirm" type={type} autoComplete="new-password" required value={confirm}
          onChange={(event) => setConfirm(event.target.value)} aria-describedby={`${id}-problem`} aria-invalid={problem !== "" && confirm !== ""} />
        <p id={`${id}-problem`} className="text-xs text-destructive empty:hidden" aria-live="polite">{problem}</p>
      </div>
    </>
  )
}

function UsernameField({ defaultValue }: { defaultValue: string }) {
  const id = useId()
  const [value, setValue] = useState(defaultValue)
  const invalid = value !== "" && !usernamePattern.test(value)
  return (
    <div className="grid gap-2">
      <Label htmlFor={id}>사용자 이름</Label>
      <Input id={id} name="username" value={value} onChange={(event) => setValue(event.target.value)} autoComplete="username"
        autoCapitalize="none" spellCheck={false} required autoFocus aria-invalid={invalid} aria-describedby={`${id}-hint`} placeholder="minji" />
      {invalid && <p id={`${id}-hint`} className="text-xs text-destructive">소문자, 숫자, 하이픈만 쓸 수 있습니다.</p>}
    </div>
  )
}

function Optional({ email, displayName, error }: { email: string; displayName: string; error: string }) {
  const id = useId()
  const [open, setOpen] = useState(/이메일|ADB|공개 키|표시 이름/.test(error))
  return (
    <Collapsible open={open} onOpenChange={setOpen} className="grid gap-4">
      <CollapsibleTrigger asChild>
        <button type="button" className="flex w-fit items-center gap-1 text-sm text-muted-foreground hover:text-foreground">
          추가 정보 (선택)
          <ChevronDown className={cn("size-4 transition-transform", open && "rotate-180")} aria-hidden="true" />
        </button>
      </CollapsibleTrigger>
      {/* Mounted while closed so the fields are still submitted. */}
      <CollapsibleContent forceMount className="grid gap-4 data-[state=closed]:hidden">
        <InputField name="display_name" label="표시 이름" defaultValue={displayName} placeholder="김민지" autoComplete="name" />
        <InputField name="email" label="이메일" type="email" defaultValue={email} placeholder="name@example.com" autoComplete="email"
          hint="비밀번호 재설정 링크를 받을 주소" />
        <div className="grid gap-2">
          <Label htmlFor={id}>ADB 공개 키</Label>
          <Textarea id={id} name="adb_key" rows={3} autoComplete="off" spellCheck={false}
            className="resize-y font-mono text-xs" placeholder="노트북을 연결하면 자동으로 등록됩니다" />
        </div>
      </CollapsibleContent>
    </Collapsible>
  )
}

export function TokenScreen({ page }: { page: TokenPage }) {
  if (page.Invalid) {
    return (
      <AuthLayout>
        <AuthCard title="링크를 사용할 수 없습니다" icon={<Link2Off aria-hidden="true" />}>
          <div className="grid gap-4">
            <p className="text-sm leading-relaxed text-muted-foreground">{page.Error}</p>
            <Button asChild variant="outline" className="w-full"><a href="/login">로그인 화면으로</a></Button>
          </div>
        </AuthCard>
      </AuthLayout>
    )
  }
  // The form posts back to the link itself; the server redirects away on success.
  const action = window.location.pathname
  if (page.Kind === "reset") {
    return (
      <AuthLayout>
        <AuthCard title="새 비밀번호 설정" description={<>
          @{page.Username} 계정의 비밀번호를 바꿉니다.
          <span className="block text-xs">{formatTime(page.Expires)}까지 유효</span>
        </>}>
          <PostForm action={action} csrf={page.CSRF} className="grid gap-4">
            {page.Error && <Message kind="error">{page.Error}</Message>}
            <input type="text" name="username" value={page.Username} autoComplete="username" readOnly hidden />
            <PasswordFields label="새 비밀번호" />
            <SubmitButton className="mt-2 w-full">비밀번호 변경</SubmitButton>
          </PostForm>
        </AuthCard>
      </AuthLayout>
    )
  }
  const inviter = page.Inviter || "관리자"
  return (
    <AuthLayout>
      <AuthCard title="가입하기" description={<>
        {inviter}님이 {page.Admin ? "관리자" : "멤버"}로 초대했습니다.
        <span className="block text-xs">{formatTime(page.Expires)}까지 유효</span>
      </>}>
        <PostForm action={action} csrf={page.CSRF} className="grid gap-4">
          {page.Error && <Message kind="error">{page.Error}</Message>}
          <UsernameField defaultValue={page.Username} />
          <PasswordFields label="비밀번호" />
          <Optional email={page.Email} displayName={page.DisplayName} error={page.Error} />
          <SubmitButton className="mt-2 w-full">가입하기</SubmitButton>
        </PostForm>
      </AuthCard>
    </AuthLayout>
  )
}
