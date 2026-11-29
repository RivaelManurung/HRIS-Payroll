"use client";

import { Suspense } from "react";
import { ParametersTab } from "@/components/app/settings/parameters-tab";
import { RatesTab } from "@/components/app/settings/rates-tab";
import { UrlTabs } from "@/components/app/url-tabs";
import { TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";

function SetupContent() {
  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Setup Payroll</h2>
      <UrlTabs values={["parameters", "rates"]}>
        <TabsList>
          <TabsTrigger value="parameters">Parameter perhitungan</TabsTrigger>
          <TabsTrigger value="rates">Tarif regulasi</TabsTrigger>
        </TabsList>
        <TabsContent value="parameters" className="mt-4">
          <ParametersTab />
        </TabsContent>
        <TabsContent value="rates" className="mt-4">
          <RatesTab />
        </TabsContent>
      </UrlTabs>
    </div>
  );
}

export default function SetupPayrollPage() {
  return (
    <Suspense fallback={null}>
      <SetupContent />
    </Suspense>
  );
}
