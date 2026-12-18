import { AuthCard, AuthLayout } from "@/components/auth"
import { InputField, Message, PostForm, SubmitButton } from "@/components/shared"

export function Login({ error, notice }: { error: string; notice?: string }) {
  return (
    <AuthLayout>
      <AuthCard title="로그인">
        <PostForm action="/login" className="grid gap-4">
          {notice && <Message kind="success">{notice}</Message>}
          {error && <Message kind="error">{error}</Message>}
          <InputField label="사용자 이름" name="username" autoComplete="username" autoCapitalize="none" spellCheck={false} autoFocus required />
          <InputField label="비밀번호" name="password" type="password" autoComplete="current-password" required />
          <SubmitButton className="mt-2 w-full">로그인</SubmitButton>
        </PostForm>
      </AuthCard>
    </AuthLayout>
  )
}
