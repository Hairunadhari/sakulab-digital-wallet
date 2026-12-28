const upstream = process.env.API_UPSTREAM || "http://127.0.0.1:8080";
const portable = process.env.WALLET_STATIC === "1";
export default {
  output: portable ? "export" : "standalone",
  poweredByHeader: false,
  experimental: { cpus: 1 },
  ...(!portable && {
    async rewrites() {
      return [{ source: "/v1/:rest*", destination: upstream + "/v1/:rest*" }];
    },
    async headers() {
      return [
        {
          source: "/:path*",
          headers: [
            { key: "X-Frame-Options", value: "DENY" },
            { key: "Referrer-Policy", value: "no-referrer" },
          ],
        },
      ];
    },
  }),
};
