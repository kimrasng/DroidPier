import { ArrowRight, Monitor, ShieldCheck, Smartphone, Terminal } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Brand, InputField, Message } from "@/components/shared"

export function Login({ error }: { error: string }) {
  return (
    <main className="grid min-h-svh lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
      <section className="flex min-w-0 flex-col justify-between gap-10 bg-[#15264a] px-6 py-7 text-white sm:px-12 lg:px-14 lg:py-10 xl:px-20">
        <Brand />
        <div className="max-w-lg">
          <Badge className="mb-5 border-blue-200/20 bg-blue-300/15 px-3 text-blue-100">
            <Terminal aria-hidden="true" /> 원격 Android 개발
          </Badge>
          <h1 className="text-3xl leading-tight font-semibold tracking-tight sm:text-4xl xl:text-5xl">
            Android 기기 관리 콘솔
          </h1>
          <p className="mt-4 max-w-sm text-sm leading-relaxed text-blue-100/85 sm:text-base">
            가상 기기와 실제 기기를 관리하고, 할당된 기기의 Android Studio 연결 정보를 확인하세요.
          </p>
          <div className="mt-8 hidden flex-wrap gap-3 sm:flex">
            <Badge className="gap-2 rounded-md border-white/15 bg-white/5 px-3 py-1.5 text-blue-100">
              <Monitor aria-hidden="true" /> 가상 기기
            </Badge>
            <Badge className="gap-2 rounded-md border-white/15 bg-white/5 px-3 py-1.5 text-blue-100">
              <Smartphone aria-hidden="true" /> 실제 기기
            </Badge>
          </div>
        </div>
        <p className="hidden items-center gap-2 text-sm text-blue-100/80 lg:flex">
          <ShieldCheck className="size-4" aria-hidden="true" /> 자체 호스팅 워크스페이스
        </p>
      </section>
      <section aria-labelledby="login-title" className="grid place-items-center px-4 py-10 sm:px-8 lg:py-14">
        <Card className="w-full max-w-md gap-5 sm:py-8">
          <CardHeader>
            <CardTitle><h2 id="login-title" className="text-2xl tracking-tight">로그인</h2></CardTitle>
            <CardDescription>DroidPier 계정으로 워크스페이스에 접속합니다.</CardDescription>
          </CardHeader>
          <CardContent className="grid gap-5">
            {error && <Message kind="error">{error}</Message>}
            <form action="/login" method="post" className="grid gap-4">
              <InputField label="사용자 이름" name="username" autoComplete="username" required />
              <InputField label="비밀번호" name="password" type="password" autoComplete="current-password" required />
              <Button type="submit" size="lg" className="mt-1 justify-between">
                로그인 <ArrowRight aria-hidden="true" />
              </Button>
            </form>
          </CardContent>
        </Card>
      </section>
    </main>
  )
}
