"use client";
import { Logo } from "@/components/Logo";

import { useState, useEffect } from "react";
import { useRouter } from "next/navigation";
import { Link } from "@/i18n/routing";
import { useTranslations } from "next-intl";
import { Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { PasswordInput } from "@/components/PasswordInput";
import { Label } from "@/components/ui/label";
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";

export default function ForgotPasswordPage() {
    const t = useTranslations("Auth");
    const router = useRouter();
    const [email, setEmail] = useState("");
    const [code, setCode] = useState("");
    const [newPassword, setNewPassword] = useState("");
    const [confirmNewPassword, setConfirmNewPassword] = useState("");
    const [loading, setLoading] = useState(false);
    const [sendingCode, setSendingCode] = useState(false);
    const [cooldown, setCooldown] = useState(0);
    const [error, setError] = useState("");
    const [successMsg, setSuccessMsg] = useState("");

    useEffect(() => {
        let timer: NodeJS.Timeout;
        if (cooldown > 0) {
            timer = setTimeout(() => setCooldown(cooldown - 1), 1000);
        }
        return () => clearTimeout(timer);
    }, [cooldown]);

    const handleSendCode = async () => {
        if (!email) {
            setError(t("enter_email_first"));
            return;
        }
        setSendingCode(true);
        setError("");
        setSuccessMsg("");

        try {
            const res = await fetch("/api/auth/send-code", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ email, purpose: "reset_password" }),
            });

            if (!res.ok) {
                const data = await res.json();
                throw new Error(data.error || "Failed to send code");
            }

            setSuccessMsg(t("code_sent"));
            setCooldown(60);
        } catch (err: any) {
            setError(err.message);
        } finally {
            setSendingCode(false);
        }
    };

    const handleReset = async (e: React.FormEvent) => {
        e.preventDefault();
        setLoading(true);
        setError("");
        setSuccessMsg("");

        if (newPassword !== confirmNewPassword) {
            setError(t("pass_mismatch"));
            setLoading(false);
            return;
        }

        try {
            const res = await fetch("/api/auth/reset-password", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ email, code, new_password: newPassword }),
            });

            if (!res.ok) {
                const data = await res.json();
                throw new Error(data.error || "Password reset failed");
            }

            // Route back to Login to use the new credentials
            router.push("/login");
        } catch (err: any) {
            setError(err.message);
        } finally {
            setLoading(false);
        }
    };

    return (
        <div className="min-h-screen flex flex-col items-center justify-center p-4 relative">
            <Link href="/" className="absolute top-8 left-8 flex items-center gap-2 font-bold text-xl">
                <Logo className="w-6 h-6 text-primary" />
                Vantage
            </Link>
            <Card className="w-full max-w-md">
                <CardHeader className="space-y-1">
                    <CardTitle className="text-2xl font-bold">{t("reset_title")}</CardTitle>
                    <CardDescription>{t("reset_desc")}</CardDescription>
                </CardHeader>
                <CardContent>
                    <form onSubmit={handleReset} className="space-y-4">
                        <div className="space-y-2">
                            <Label htmlFor="email">{t("email_label")}</Label>
                            <Input
                                id="email"
                                type="email"
                                placeholder={t("email_placeholder")}
                                value={email}
                                onChange={(e) => setEmail(e.target.value)}
                                required
                            />
                        </div>
                        <div className="space-y-2">
                            <Label htmlFor="code">{t("code_label")}</Label>
                            <div className="flex gap-2">
                                <Input
                                    id="code"
                                    type="text"
                                    placeholder={t("code_placeholder")}
                                    maxLength={6}
                                    value={code}
                                    onChange={(e) => setCode(e.target.value)}
                                    required
                                    className="flex-1"
                                />
                                <Button
                                    type="button"
                                    variant="outline"
                                    onClick={handleSendCode}
                                    disabled={cooldown > 0 || sendingCode || !email}
                                    className="w-32"
                                >
                                    {sendingCode ? <Loader2 className="h-4 w-4 animate-spin" /> : cooldown > 0 ? `${cooldown}s` : t("send_code")}
                                </Button>
                            </div>
                        </div>
                        <div className="space-y-2">
                            <Label htmlFor="newPassword">{t("password_label")}</Label>
                            <PasswordInput
                                id="newPassword"
                                value={newPassword}
                                onChange={(e) => setNewPassword(e.target.value)}
                                required
                            />
                        </div>
                        <div className="space-y-2">
                            <Label htmlFor="confirmNewPassword">{t("password_confirm")}</Label>
                            <PasswordInput
                                id="confirmNewPassword"
                                value={confirmNewPassword}
                                onChange={(e) => setConfirmNewPassword(e.target.value)}
                                required
                            />
                        </div>
                        {error && <div className="text-sm text-destructive">{error}</div>}
                        {successMsg && <div className="text-sm text-green-600 dark:text-green-400">{successMsg}</div>}
                        <Button type="submit" className="w-full" disabled={loading}>
                            {loading && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
                            {t("reset_btn")}
                        </Button>
                    </form>
                </CardContent>
                <CardFooter className="flex justify-center">
                    <div className="text-sm text-muted-foreground">
                        <Link href="/login" className="text-primary hover:underline">
                            {t("back_login")}
                        </Link>
                    </div>
                </CardFooter>
            </Card>
        </div>
    );
}
