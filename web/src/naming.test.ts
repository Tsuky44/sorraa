import { describe, expect, it } from "vitest";

import type { NamingTokenEntry } from "./api/client";
import { exampleFor, exampleOf, insertToken, tokensFor } from "./naming";

describe("insertToken", () => {
  it("puts the token at the caret and moves the caret after it", () => {
    expect(insertToken("{title} - ", "{year}", 10, 10, 255)).toEqual({
      text: "{title} - {year}",
      caret: 16,
    });
    expect(insertToken("S{season:00}", "{Series Title}", 0, 0, 255)).toEqual({
      text: "{Series Title}S{season:00}",
      caret: 14,
    });
  });

  it("replaces what is selected, whichever way it was selected", () => {
    expect(insertToken("{title} XXX {year}", "{quality}", 8, 11, 255)).toEqual({
      text: "{title} {quality} {year}",
      caret: 17,
    });
    expect(insertToken("{title} XXX {year}", "{quality}", 11, 8, 255)).toEqual({
      text: "{title} {quality} {year}",
      caret: 17,
    });
  });

  it("goes to the end when the caret is beyond the text", () => {
    expect(insertToken("{title} ", "{group}", 99, 99, 255)).toEqual({
      text: "{title} {group}",
      caret: 15,
    });
  });

  it("leaves a template that would grow past its limit", () => {
    expect(insertToken("{title}", "{episode_title}", 7, 7, 12)).toEqual({
      text: "{title}",
      caret: 7,
    });
  });
});

const entry = (
  token: string,
  group: NamingTokenEntry["group"],
  targets: NamingTokenEntry["targets"],
  movieExample?: string,
  seriesExample?: string,
): NamingTokenEntry => ({
  token,
  group,
  targets,
  known: true,
  ...(movieExample === undefined ? {} : { movieExample }),
  ...(seriesExample === undefined ? {} : { seriesExample }),
});

describe("tokensFor", () => {
  const catalog = [
    entry("{title}", "short", ["movie_file", "episode_file"]),
    entry(
      "{Movie Title}",
      "movie",
      ["movie_file", "movie_folder"],
      "The Matrix",
    ),
    entry(
      "{ImdbId}",
      "ids",
      ["movie_file", "episode_file"],
      "tt0133093",
      "tt0903747",
    ),
    entry(
      "{Series Title}",
      "series",
      ["episode_file"],
      undefined,
      "Breaking Bad",
    ),
  ];

  it("lists the tokens of a template by group, in the order groups are shown", () => {
    expect(
      tokensFor(catalog, "movie_file").map((listed) => [
        listed.group,
        listed.tokens.map((token) => token.token),
      ]),
    ).toEqual([
      ["movie", ["{Movie Title}"]],
      ["ids", ["{ImdbId}"]],
      ["short", ["{title}"]],
    ]);
  });

  it("gives the example of the kind the template names", () => {
    expect(exampleOf(catalog[2] as NamingTokenEntry, "movie_file")).toBe(
      "tt0133093",
    );
    expect(exampleOf(catalog[2] as NamingTokenEntry, "episode_file")).toBe(
      "tt0903747",
    );
    expect(exampleOf(catalog[0] as NamingTokenEntry, "movie_file")).toBe("");
  });
});

describe("exampleFor", () => {
  it("shows a template within the path it takes part in", () => {
    const examples = {
      movie: "The Matrix (1999)/The Matrix.mkv",
      episode: "Breaking Bad/Season 02/x.mkv",
      multiEpisode: "",
    };
    expect(exampleFor("movieFolder", examples)).toBe(
      "The Matrix (1999)/The Matrix.mkv",
    );
    expect(exampleFor("seasonFolder", examples)).toBe(
      "Breaking Bad/Season 02/x.mkv",
    );
  });
});
