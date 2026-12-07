// Stylelint: literal values (colours, sizes, fonts...) appear only in
// src/kit/tokens.css; the CSS of features and of the app only lays things
// out (docs/ARCHITECTURE.md §10). How things look is decided in src/kit.

/** Properties whose value must be a design token (var(--...)) or a keyword. */
const TOKEN_PROPERTIES = [
  "/color$/",
  "fill",
  "stroke",
  "background",
  "/^border(-top|-right|-bottom|-left)?(-width)?$/",
  "/^outline(-width|-offset)?$/",
  "box-shadow",
  "/radius$/",
  "font",
  "font-family",
  "font-size",
  "font-weight",
  "line-height",
  "letter-spacing",
  "/^(margin|padding|gap|row-gap|column-gap)/",
  "/^(width|height|min-width|min-height|max-width|max-height)$/",
  "/^(inset|top|right|bottom|left)$/",
  "z-index",
  "opacity",
  "transition",
  "/^transition-/",
  "/^animation/",
];

/** What a feature's or the app's CSS may set: layout only. */
const LAYOUT_PROPERTIES = [
  "display",
  "/^grid/",
  "/^flex/",
  "/^(align|justify|place)-/",
  "order",
  "gap",
  "row-gap",
  "column-gap",
  "/^margin/",
  "/^padding/",
  "width",
  "height",
  "/^(min|max)-(width|height)$/",
  "/^overflow/",
  "position",
  "inset",
  "top",
  "right",
  "bottom",
  "left",
  "box-sizing",
];

export default {
  extends: ["stylelint-config-standard", "stylelint-config-css-modules"],
  plugins: ["stylelint-declaration-strict-value"],
  rules: {
    // CSS Modules class names are used from TypeScript: camelCase.
    "selector-class-pattern": [
      "^[a-z][a-zA-Z0-9]*$",
      { message: "Use camelCase class names (they are used from TypeScript)" },
    ],
    "color-no-hex": true,
    "color-named": "never",
    "function-disallowed-list": [
      "rgb",
      "rgba",
      "hsl",
      "hsla",
      "hwb",
      "lab",
      "lch",
      "oklab",
      "oklch",
      "color",
      "color-mix",
    ],
    "scale-unlimited/declaration-strict-value": [
      TOKEN_PROPERTIES,
      {
        ignoreValues: [
          "inherit",
          "initial",
          "unset",
          "currentcolor",
          "transparent",
          "none",
          "0",
          "auto",
          "100%",
          "solid",
          "inset",
          "anywhere",
        ],
        // calc() of tokens is allowed; the colour functions are disallowed above.
        ignoreFunctions: true,
        expandShorthand: true,
        message: 'Use a design token from src/kit/tokens.css for "${property}", not "${value}"',
      },
    ],
  },
  overrides: [
    {
      // The one place for literal values.
      files: ["src/kit/tokens.css"],
      rules: {
        "color-no-hex": null,
        "color-named": null,
        "function-disallowed-list": null,
        "scale-unlimited/declaration-strict-value": null,
      },
    },
    {
      files: ["src/features/**/*.css", "src/app/**/*.css"],
      rules: {
        "property-allowed-list": [
          LAYOUT_PROPERTIES,
          { message: (p) => `Features and the app lay out only; "${p}" belongs in src/kit` },
        ],
      },
    },
  ],
};
