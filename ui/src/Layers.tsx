export function Layers({ active }: { active: boolean }) {
  const grid = Array.from({ length: 15 }, (_, i) => i * 44 - 80);
  return (
    <svg
      className={"art" + (active ? " live" : "")}
      viewBox="0 0 460 270"
      aria-hidden="true"
    >
      <defs>
        <linearGradient id="upper" x1="0" y1=".1" x2=".95" y2=".88">
          <stop stopColor="#f3ffff" />
          <stop offset=".5" stopColor="#bbddff" />
          <stop offset="1" stopColor="#618aff" />
        </linearGradient>
        <linearGradient id="left">
          <stop stopColor="#558cff" />
          <stop offset="1" stopColor="#b6ffff" />
        </linearGradient>
        <linearGradient id="right">
          <stop stopColor="#578dff" />
          <stop offset="1" stopColor="#0038b5" />
        </linearGradient>
        <radialGradient id="aura">
          <stop stopColor="#60e6ff" stopOpacity=".93" />
          <stop offset="1" stopColor="#2781ff" stopOpacity="0" />
        </radialGradient>
        <g id="layer" strokeWidth="1.1" strokeLinejoin="round">
          <path
            d="M-102 0 Q-107 4 -102 8 L-5 60 Q0 63 5 60 L102 8 Q107 4 102 0 L5 -52 Q0 -55 -5 -52Z"
            fill="url(#upper)"
            stroke="#efffff"
          />
          <path
            d="M-104.5 4 L-104.5 19 Q-105 22 -100 25 L-6 76 Q-3 78 0 78 L0 61.5 Q-3 61 -6 60 L-101 9 Q-104 7 -104.5 4"
            fill="url(#left)"
            stroke="#acdcff"
          />
          <path
            d="M104.5 4 L104.5 19 Q105 22 100 25 L6 76 Q3 78 0 78 L0 61.5 Q3 61 6 60 L101 9 Q104 7 104.5 4"
            fill="url(#right)"
            stroke="#87c7ff"
          />
          <path d="M-19 59l10 5m-6-2v5m4-3v5" stroke="#286bf5" opacity=".8" />
          <g fill="#e1ffff">
            <circle cx="77" cy="29" r="1.7" />
            <circle cx="85" cy="25" r="1.7" />
            <circle cx="93" cy="21" r="1.7" />
          </g>
        </g>
      </defs>
      <g opacity=".17" stroke="#bddbff" strokeWidth=".7">
        {grid.map((x) => (
          <path key={x} d={"M" + x + " -40l-610 330 M" + x + " -40l610 330"} />
        ))}
      </g>
      <path
        d="M28 52L254 174 420 84 455 103M79 265L350 118L350 54 421 16M3 179L95 129 341 262M380 183l83 45"
        stroke="#78caff"
        strokeWidth="1.1"
        fill="none"
        opacity=".76"
      />
      {[
        [79, 79],
        [125, 145],
        [350, 54],
        [420, 84],
        [111, 248],
        [417, 203],
        [338, 260],
        [203, 43],
        [45, 156],
      ].map(([x, y]) => (
        <g key={x}>
          <circle cx={x} cy={y} r={8} fill="#82d8ff" opacity=".17" />
          <circle cx={x} cy={y} r={3.3} fill="#c6f7ff" />
        </g>
      ))}
      <ellipse cx="263" cy="165" rx="189" ry="134" fill="url(#aura)" />
      <g transform="translate(260 66)">
        <use href="#layer" y="93" opacity=".54" />
        <use href="#layer" y="50" opacity=".82" />
        <g className="top">
          <use href="#layer" y="6" />
          <g
            transform="matrix(.92 .48 -.86 .51 -3 9)"
            fill="none"
            stroke="#2850ee"
            strokeWidth="8"
            strokeLinecap="round"
            strokeLinejoin="round"
          >
            <path d="M-35-16H16L-4 5C29 -12 34 31 8 34Q-3 36 -8 29M-29 -32H-21V3Q-21 17 -8 14" />
          </g>
        </g>
      </g>
    </svg>
  );
}
