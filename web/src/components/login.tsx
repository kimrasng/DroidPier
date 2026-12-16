import { ThemeToggle } from "@/components/theme"
import { Brand, InputField, Message, PostForm, SubmitButton } from "@/components/shared"

export function Login({ error }: { error: string }) {
  return (
    <main className="grid min-h-svh place-items-center px-4 py-10">
      <ThemeToggle className="absolute top-3 right-3" />
      <div className="grid w-full max-w-sm gap-8">
        <div className="justify-self-center">
          <Brand />
        </div>
        <div className="grid gap-1 text-center">
          <h1 className="text-2xl font-semibold tracking-tight">로그인</h1>
          <p className="text-sm text-muted-foreground">사용자 이름과 비밀번호를 입력하세요.</p>
        </div>
        {error && <Message kind="error">{error}</Message>}
        <PostForm action="/login" className="grid gap-4">
          <InputField label="사용자 이름" name="username" autoComplete="username" autoFocus required />
          <InputField label="비밀번호" name="password" type="password" autoComplete="current-password" required />
          <SubmitButton className="w-full">로그인</SubmitButton>
        </PostForm>
      </div>
    </main>
  )
}
