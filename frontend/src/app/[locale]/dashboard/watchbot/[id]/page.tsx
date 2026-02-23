"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import { useRouter } from "@/i18n/routing";
import { ArrowLeft, Clock, AlertTriangle, ShieldCheck, ExternalLink, Activity, Info } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@/components/ui/card";
import { useTranslations } from "next-intl";

interface TimelineChange {
    id: number;
    page_url: string;
    severity: string;
    analysis: string;
    diff_unified: string;
    created_at: string;
}

interface Competitor {
    id: number;
    name: string;
    domain: string;
}

export default function CompetitorTimelinePage() {
    const params = useParams();
    const router = useRouter();
    const t = useTranslations("WatchBot.Timeline");
    const competitorId = params.id as string;

    const [competitor, setCompetitor] = useState<Competitor | null>(null);
    const [timeline, setTimeline] = useState<TimelineChange[]>([]);
    const [loading, setLoading] = useState(true);

    useEffect(() => {
        fetch(`/api/watchbot/competitor/${competitorId}`, {
            credentials: "include",
        })
            .then((res) => {
                if (!res.ok) throw new Error("Failed to load timeline");
                return res.json();
            })
            .then((json) => {
                setCompetitor(json.competitor);
                setTimeline(json.timeline || []);
                setLoading(false);
            })
            .catch((err) => {
                console.error(err);
                setLoading(false);
            });
    }, [competitorId]);

    if (loading) {
        return <div className="p-12 text-center animate-pulse text-muted-foreground">{t("loading")}</div>;
    }

    if (!competitor) {
        return (
            <div className="space-y-8 max-w-5xl mx-auto">
                <Button variant="ghost" size="icon" onClick={() => router.push("/dashboard")}>
                    <ArrowLeft className="w-5 h-5" />
                </Button>
                <div className="p-12 text-center text-destructive bg-destructive/10 rounded-xl border border-destructive/20 mt-8">
                    <AlertTriangle className="w-10 h-10 mx-auto mb-4 opacity-80" />
                    <h2 className="text-lg font-bold">{t("not_found")}</h2>
                </div>
            </div>
        );
    }

    return (
        <div className="space-y-8 max-w-5xl mx-auto">
            {/* Header */}
            <div className="flex items-center gap-4">
                <Button variant="ghost" size="icon" onClick={() => router.push("/dashboard")}>
                    <ArrowLeft className="w-5 h-5" />
                </Button>
                <div>
                    <h1 className="text-3xl font-bold tracking-tight">{competitor.name}</h1>
                    <a
                        href={`https://${competitor.domain}`}
                        target="_blank"
                        rel="noreferrer"
                        className="text-muted-foreground mt-1 flex items-center gap-1 hover:text-primary transition-colors text-sm"
                    >
                        {competitor.domain}
                        <ExternalLink className="w-3 h-3" />
                    </a>
                </div>
            </div>

            {/* Timeline Stream */}
            <div className="space-y-6 relative before:absolute before:inset-0 before:ml-5 before:-translate-x-px md:before:mx-auto md:before:translate-x-0 before:h-full before:w-0.5 before:bg-gradient-to-b before:from-transparent before:via-border before:to-transparent">
                {timeline.length === 0 ? (
                    <div className="text-center py-12 text-muted-foreground bg-muted/20 rounded-xl border border-dashed">
                        <ShieldCheck className="w-12 h-12 mx-auto mb-4 opacity-50 text-emerald-500" />
                        <h3 className="text-lg font-medium text-foreground">{t("empty.title")}</h3>
                        <p>{t("empty.desc")}</p>
                    </div>
                ) : (
                    timeline.map((change, idx) => (
                        <div key={change.id} className="relative flex items-center justify-between md:justify-normal md:odd:flex-row-reverse group is-active">
                            {/* Timeline Marker */}
                            <div
                                className={`flex items-center justify-center w-10 h-10 rounded-full border-4 border-background shadow shrink-0 md:order-1 md:group-odd:-translate-x-1/2 md:group-even:translate-x-1/2
                  ${change.severity === "critical"
                                        ? "bg-destructive text-destructive-foreground"
                                        : change.severity === "important"
                                            ? "bg-orange-500 text-white"
                                            : "bg-muted text-muted-foreground"
                                    }
                `}
                            >
                                {change.severity === "critical" ? <AlertTriangle className="w-4 h-4" /> : <Activity className="w-4 h-4" />}
                            </div>

                            {/* Card Content */}
                            <Card className="w-[calc(100%-4rem)] md:w-[calc(50%-2.5rem)] hover:shadow-lg transition-all duration-300 hover:border-primary/30">
                                <CardHeader className="pb-3">
                                    <div className="flex justify-between items-start mb-2">
                                        <div className="flex items-center gap-2 text-xs font-semibold text-muted-foreground bg-muted px-2 py-1 rounded-md">
                                            <Clock className="w-3 h-3" />
                                            {new Date(change.created_at).toLocaleString()}
                                        </div>
                                        <div
                                            className={`text-[10px] font-bold tracking-wider uppercase px-2 py-0.5 rounded-full border ${change.severity === "critical"
                                                ? "bg-destructive/10 text-destructive border-destructive/20"
                                                : change.severity === "important"
                                                    ? "bg-orange-500/10 text-orange-500 border-orange-500/20"
                                                    : "bg-secondary text-secondary-foreground"
                                                }`}
                                        >
                                            {change.severity}
                                        </div>
                                    </div>
                                    <CardTitle className="text-lg leading-tight">
                                        {change.analysis.split("\n")[0] || t("card.shift_detected")}
                                    </CardTitle>
                                    <CardDescription className="text-xs break-all mt-1 flex items-center gap-1">
                                        <GlobeIcon url={change.page_url} />
                                        <a href={change.page_url} target="_blank" rel="noreferrer" className="hover:underline">
                                            {change.page_url}
                                        </a>
                                    </CardDescription>
                                </CardHeader>

                                <CardContent className="space-y-4">
                                    <AnalysisDisplay analysisStr={change.analysis} />

                                    {change.diff_unified && (
                                        <div className="bg-zinc-950 rounded-lg overflow-hidden border border-zinc-800 shadow-inner">
                                            <div className="bg-zinc-900 border-b border-zinc-800 px-3 py-1.5 flex items-center justify-between text-[11px] font-mono text-zinc-400">
                                                <span>{t("card.raw_diff")}</span>
                                                <Info className="w-3 h-3" />
                                            </div>
                                            <pre className="p-3 text-xs w-full overflow-x-auto text-zinc-300 font-mono leading-relaxed">
                                                <code>
                                                    {change.diff_unified.split("\n").map((line, i) => (
                                                        <div
                                                            key={i}
                                                            className={`${line.startsWith("+")
                                                                ? "bg-emerald-500/10 text-emerald-400 w-full inline-block px-1 rounded-sm"
                                                                : line.startsWith("-")
                                                                    ? "bg-rose-500/10 text-rose-400 w-full inline-block px-1 rounded-sm"
                                                                    : ""
                                                                }`}
                                                        >
                                                            {line}
                                                        </div>
                                                    ))}
                                                </code>
                                            </pre>
                                        </div>
                                    )}
                                </CardContent>
                            </Card>
                        </div>
                    ))
                )}
            </div>
        </div>
    );
}

// Subcomponent to parse and display structured JSON analysis
function AnalysisDisplay({ analysisStr }: { analysisStr: string }) {
    try {
        const data = JSON.parse(analysisStr);
        if (data.change_type) {
            return (
                <div className="space-y-3">
                    {/* Visual Badge based on change type */}
                    <div className="flex items-center gap-2 mb-2">
                        {data.change_type === "pricing_change" && (
                            <span className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md bg-blue-500/10 text-blue-600 border border-blue-500/20 text-xs font-bold uppercase tracking-wider">
                                💰 Pricing Change
                            </span>
                        )}
                        {data.change_type === "feature_release" && (
                            <span className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md bg-purple-500/10 text-purple-600 border border-purple-500/20 text-xs font-bold uppercase tracking-wider">
                                ✨ Feature Release
                            </span>
                        )}
                        {data.change_type === "messaging_pivot" && (
                            <span className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md bg-orange-500/10 text-orange-600 border border-orange-500/20 text-xs font-bold uppercase tracking-wider">
                                📢 Strategic Pivot
                            </span>
                        )}
                        {data.change_type === "minor_update" && (
                            <span className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md bg-zinc-500/10 text-zinc-600 border border-zinc-500/20 text-xs font-bold uppercase tracking-wider">
                                🔧 Minor Update
                            </span>
                        )}
                    </div>
                    
                    {/* Analysis Narrative */}
                    <div className="text-sm bg-muted/40 p-3 rounded-lg border border-border/50 text-foreground/90 leading-relaxed font-medium">
                        {data.analysis}
                    </div>

                    {/* Structured Data Visualization */}
                    {data.structured_data && Object.keys(data.structured_data).length > 0 && (
                        <div className="bg-background rounded-md border p-3 mt-2 grid grid-cols-2 gap-2 text-sm shadow-sm">
                            {Object.entries(data.structured_data).map(([key, val]) => (
                                <div key={key} className="flex flex-col">
                                    <span className="text-[10px] text-muted-foreground uppercase font-bold tracking-wider">{key.replace(/_/g, ' ')}</span>
                                    <span className="font-semibold">{String(val)}</span>
                                </div>
                            ))}
                        </div>
                    )}
                </div>
            );
        }
    } catch (e) {
        // Fallback for legacy plain text analysis
    }

    // Fallback View
    return (
        <div className="text-sm bg-muted/40 p-3 rounded-lg border border-border/50 text-foreground/90 leading-relaxed font-medium">
            {analysisStr}
        </div>
    );
}

function GlobeIcon({ url }: { url: string }) {
    return (
        <svg className="w-3 h-3 text-muted-foreground mr-0.5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M21 12a9 9 0 01-9 9m9-9a9 9 0 00-9-9m9 9H3m9 9a9 9 0 01-9-9m9 9c1.657 0 3-4.03 3-9s-1.343-9-3-9m0 18c-1.657 0-3-4.03-3-9s1.343-9 3-9m-9 9a9 9 0 019-9" />
        </svg>
    );
}
