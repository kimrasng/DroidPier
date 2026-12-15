import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Brand, InputField, Message } from "@/components/shared"

export function Login({ error }: { error: string }) {
  return (
    <main className="grid min-h-svh place-items-center px-4 py-10">
      <div className="grid w-full max-w-sm gap-6">
        <div className="justify-self-center">
          <Brand />
        </div>
        <Card>
          <CardHeader>
            <CardTitle><h1 className="text-xl">로그인</h1></CardTitle>
            <CardDescription>DroidPier 계정으로 접속합니다.</CardDescription>
          </CardHeader>
          <CardContent className="grid gap-5">
            {error && <Message kind="error">{error}</Message>}
            <form action="/login" method="post" className="grid gap-4">
              <InputField label="사용자 이름" name="username" autoComplete="username" required />
              <InputField label="비밀번호" name="password" type="password" autoComplete="current-password" required />
              <Button type="submit" className="w-full">로그인</Button>
            </form>
          </CardContent>
        </Card>
      </div>
    </main>
  )
}
