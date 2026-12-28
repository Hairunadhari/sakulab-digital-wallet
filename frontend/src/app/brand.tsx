import {
  WalletMinimal,
  ArrowUpRight,
  ArrowDownLeft,
  Check,
  Radio,
} from "lucide-react";
export function Brand() {
  return (
    <div className="brand">
      <span>
        <WalletMinimal size={23} />
      </span>
      SakuLab
    </div>
  );
}
export function Lines() {
  return (
    <svg
      className="lines"
      aria-hidden="true"
      viewBox="0 0 670 610"
      preserveAspectRatio="xMidYMid slice"
    >
      {Array.from({ length: 26 }, (_, i) => (
        <path
          key={i}
          d={
            "M -40 " +
            (455 + i * 9) +
            " C 135 " +
            (550 - i * 12) +
            " 280 " +
            (110 + i * 23) +
            " 410 " +
            (230 + i * 13) +
            " S 665 " +
            (406 - i * 17) +
            " 790 " +
            (28 - i * 10)
          }
          fill="none"
          stroke="currentColor"
          strokeWidth="1.15"
        />
      ))}
    </svg>
  );
}
export function Intro() {
  return (
    <aside className="intro">
      <Lines />
      <Brand />
      <div className="pitch">
        <div className="tag">
          <Radio size={16} /> Sandbox interaktif
        </div>
        <h1>
          Dompet digital.
          <br />
          <em>Saldo simulasi.</em>
        </h1>
        <p>
          Jelajahi cara kerja isi saldo dan transfer dalam satu ruang uji, tanpa
          uang sungguhan.
        </p>
      </div>
      <div className="art" aria-hidden="true">
        <div className="sample">
          <div className="flex items-center justify-between">
            <WalletMinimal size={27} />
            <span>SAKULAB &nbsp; / &nbsp; DEMO</span>
          </div>
          <small>Saldo tersedia</small>
          <strong>Rp65.000</strong>
          <div className="chips">
            <span>
              <ArrowDownLeft />
              Isi saldo
            </span>
            <span>
              <ArrowUpRight />
              Transfer
            </span>
          </div>
        </div>
        <div className="sample-notice">
          <i>
            <Check size={19} />
          </i>
          <div>
            <strong>Transfer berhasil</strong>
            <small>Ke @bima</small>
          </div>
          <b>Rp35.000</b>
        </div>
      </div>
    </aside>
  );
}
